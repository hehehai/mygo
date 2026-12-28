//go:build !js

package mygo

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/update"
	"github.com/egoist/mygo/internal/updatehttp"
)

// updateKeys are the private keys of the public keys updateServer returns.
var updateKeys sync.Map

// updateServer serves a signed update whose app holds main with content,
// and with deltaFrom, a delta of it from that version of installedApp.
// requests counts the requests of each file.
func updateServer(t *testing.T, version, content, deltaFrom string) (srv *httptest.Server, key string, m update.Manifest, requests func(string) int) {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(nil)
	updateKeys.Store(base64.StdEncoding.EncodeToString(pub), priv)
	src := t.TempDir()
	app := "app"
	if runtime.GOOS == "darwin" {
		app = "Test.app"
	}
	main := filepath.Join(src, app, "main")
	if err := os.MkdirAll(filepath.Dir(main), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(main, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, app, "resource"), []byte("unchanged"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, app, "code"), newCode, 0o644); err != nil {
		t.Fatal(err)
	}
	entries := []string{app}
	if runtime.GOOS != "darwin" {
		// Elsewhere the archive holds the files of the app directory.
		src, entries = filepath.Join(src, app), []string{"code", "main", "resource"}
	}
	var archive bytes.Buffer
	if err := update.WriteArchive(&archive, src, entries); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(archive.Bytes())
	m = update.Manifest{Version: version, Notes: "- Faster", Date: "2026-09-27T10:00:00Z", Size: int64(archive.Len()), Signature: update.Sign(priv, sum[:]),
		Signature2: update.SignFile(priv, update.File{App: packageIdentifier, Kind: "archive", Target: updateTarget(), Version: version}, sum[:]),
		Release:    update.SignRelease(priv, version, "", sum[:])}
	var mu sync.Mutex
	counts := map[string]int{}
	mux := http.NewServeMux()
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		counts[r.URL.Path]++
		mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	m.URL = srv.URL + "/app.tar.gz"
	mux.HandleFunc("/app.tar.gz", func(w http.ResponseWriter, r *http.Request) { w.Write(archive.Bytes()) })
	if deltaFrom != "" {
		old, _ := installedApp(t)
		var delta bytes.Buffer
		if err := update.WriteDelta(&delta, deltaFrom, version, old, filepath.Join(src, entries[0]), nil); runtime.GOOS != "darwin" {
			delta.Reset()
			err = update.WriteDelta(&delta, deltaFrom, version, old, src, entries)
		} else if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(delta.Bytes())
		m.Deltas = []update.Delta{{From: deltaFrom, URL: srv.URL + "/app.delta", Size: int64(delta.Len()), Signature: update.Sign(priv, sum[:]),
			Signature2: update.SignFile(priv, update.File{App: packageIdentifier, Kind: "delta", Target: updateTarget(), Version: version, From: deltaFrom}, sum[:]),
			Release:    update.SignRelease(priv, version, deltaFrom, sum[:])}}
		mux.HandleFunc("/app.delta", func(w http.ResponseWriter, r *http.Request) { w.Write(delta.Bytes()) })
	}
	mux.HandleFunc("/update.json", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(m) })
	return srv, base64.StdEncoding.EncodeToString(pub), m, func(path string) int {
		mu.Lock()
		defer mu.Unlock()
		return counts[path]
	}
}

// installedApp creates what an update replaces, holding main with "v1".
func installedApp(t *testing.T) (target, main string) {
	t.Helper()
	dir := t.TempDir()
	target = dir
	if runtime.GOOS == "darwin" {
		target = filepath.Join(dir, "My App.app")
	}
	main = filepath.Join(target, "main")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(main, []byte("v1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "resource"), []byte("unchanged"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "code"), oldCode, 0o644); err != nil {
		t.Fatal(err)
	}
	return target, main
}

// oldCode is a file of installedApp, which newCode, of the update, changes
// a little: a delta patches it.
var oldCode, newCode = func() ([]byte, []byte) {
	r := rand.New(rand.NewPCG(1, 2))
	old := make([]byte, 64<<10)
	for i := range old {
		old[i] = byte(r.Uint32())
	}
	new := bytes.Clone(old)
	for range 20 {
		new[r.IntN(len(new))]++
	}
	return old, new
}()

func TestUpdater(t *testing.T) {
	ctx := context.Background()
	srv, key, m, _ := updateServer(t, "1.2.0", "v2", "")

	if _, err := Updater.Check(ctx); err != ErrUpdatesDisabled {
		t.Errorf("Check without updates: %v", err)
	}
	up, err := checkUpdate(ctx, feedSource(srv.URL+"/update.json"), key, "1.1.9", false)
	if err != nil || up == nil || up.Version != "1.2.0" || up.Notes != "- Faster" || up.Date.Year() != 2026 {
		t.Fatalf("checkUpdate = %+v, %v", up, err)
	}
	// An app on a prerelease, whose user turned prereleases off, takes no
	// older version, and the release of its version once there is one.
	for _, current := range []string{"1.2.0", "1.10.0", "1.3.0-beta.1"} {
		if up, err := checkUpdate(ctx, feedSource(srv.URL+"/update.json"), key, current, false); up != nil || err != nil {
			t.Errorf("checkUpdate from %s = %+v, %v", current, up, err)
		}
	}
	if up, err := checkUpdate(ctx, feedSource(srv.URL+"/update.json"), key, "1.2.0-rc.1", false); err != nil || up == nil || up.Version != "1.2.0" {
		t.Errorf("checkUpdate from 1.2.0-rc.1 = %+v, %v", up, err)
	}
	// Feeds of updates.url are the same with prereleases on.
	if up, err := checkUpdate(ctx, feedSource(srv.URL+"/update.json"), key, "1.1.9", true); err != nil || up == nil || up.Version != "1.2.0" {
		t.Errorf("checkUpdate with prereleases = %+v, %v", up, err)
	}
	if _, err := checkUpdate(ctx, feedSource("http://example.com/update.json"), key, "1.0.0", false); err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Errorf("plain HTTP: %v", err)
	}
	// A feed with nothing published yet: up to date, not an error, and so
	// is a source that says so; other failures stay errors.
	if up, err := checkUpdate(ctx, feedSource(srv.URL+"/missing/update.json"), key, "1.0.0", false); up != nil || err != nil {
		t.Errorf("checkUpdate of a feed with no manifest = %+v, %v", up, err)
	}
	for _, e := range []error{fmt.Errorf("nothing at %s: %w", srv.URL, fs.ErrNotExist), fmt.Errorf("%w", ErrNotPublished)} {
		if up, err := checkUpdate(ctx, errSource{e}, key, "1.0.0", false); up != nil || err != nil {
			t.Errorf("checkUpdate of a source that has nothing (%v) = %+v, %v", e, up, err)
		}
	}
	if _, err := checkUpdate(ctx, errSource{errors.New("offline")}, key, "1.0.0", false); err == nil || !strings.Contains(err.Error(), "offline") {
		t.Errorf("checkUpdate of a failing source: %v", err)
	}

	target, main := installedApp(t)
	quit := runningApp(t)
	var progress [2]int64
	err = installUpdate(ctx, httpGet, up.manifest, key, up.current, target, func(n, total int64) { progress = [2]int64{n, total} })
	if err != nil {
		t.Fatal(err)
	}
	quit()
	if b, _ := os.ReadFile(main); string(b) != "v2" {
		t.Errorf("after the update main = %q", b)
	}
	if progress != [2]int64{m.Size, m.Size} {
		t.Errorf("progress = %v, want %d", progress, m.Size)
	}
	if leftovers := leftoversBeside(target); runtime.GOOS == "darwin" && len(leftovers) > 0 {
		t.Errorf("left behind: %q", leftovers)
	}

	// A tampered archive, or one signed with another key, is refused and
	// changes nothing.
	target, main = installedApp(t)
	bad := up.manifest
	bad.Signature2 = base64.StdEncoding.EncodeToString(make([]byte, 64))
	if err := installUpdate(ctx, httpGet, bad, key, up.current, target, nil); err == nil || !strings.Contains(err.Error(), "signed") {
		t.Errorf("bad signature: %v", err)
	}
	// So is an archive signed with the app's key for another version,
	// platform or app, or with the bare signature of its digest alone: a
	// feed that served an older version's archive as this one's, another
	// platform's, or that of another app signed with the same key, is not
	// believed.
	for _, f := range []update.File{
		{App: packageIdentifier, Kind: "archive", Target: updateTarget(), Version: "1.1.0"},
		{App: packageIdentifier, Kind: "archive", Target: "plan9-386", Version: up.Version},
		{App: packageIdentifier, Kind: "delta", Target: updateTarget(), Version: up.Version},
		{App: "com.example.other", Kind: "archive", Target: updateTarget(), Version: up.Version},
	} {
		priv, _ := updateKeys.Load(key)
		resp, err := http.Get(up.manifest.URL)
		if err != nil {
			t.Fatal(err)
		}
		archive, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		sum := sha256.Sum256(archive)
		replayed := up.manifest
		replayed.Signature2 = update.SignFile(priv.(ed25519.PrivateKey), f, sum[:])
		if err := installUpdate(ctx, httpGet, replayed, key, up.current, target, nil); err == nil || !strings.Contains(err.Error(), "signed") {
			t.Errorf("signed as %+v: %v", f, err)
		}
	}
	bare := up.manifest
	bare.Signature2 = bare.Signature
	if err := installUpdate(ctx, httpGet, bare, key, up.current, target, nil); err == nil || !strings.Contains(err.Error(), "signed") {
		t.Errorf("the bare signature: %v", err)
	}

	// The archive's own signature alone (a manifest of before release
	// signatures) is not enough: it does not say what version it is.
	old := up.manifest
	old.Signature2, old.Release = "", ""
	if err := installUpdate(ctx, httpGet, old, key, up.current, target, nil); err == nil || !strings.Contains(err.Error(), "signed") {
		t.Errorf("no release signature: %v", err)
	}
	// A manifest of the actnow fork before signature2 carries the release
	// signature alone, which binds the version: tampered, or offered as
	// another version, it is refused.
	relOnly := up.manifest
	relOnly.Signature2 = ""
	tampered := relOnly
	tampered.Release = base64.StdEncoding.EncodeToString(make([]byte, 64))
	if err := installUpdate(ctx, httpGet, tampered, key, up.current, target, nil); err == nil || !strings.Contains(err.Error(), "signed") {
		t.Errorf("bad release signature: %v", err)
	}
	for _, v := range []string{"9.9.9", "1.2.0-beta.1"} {
		replay := relOnly
		replay.Version = v
		if err := installUpdate(ctx, httpGet, replay, key, up.current, target, nil); err == nil || !strings.Contains(err.Error(), "signed") {
			t.Errorf("the archive of 1.2.0 as %s by its release signature: %v", v, err)
		}
	}
	// A signed archive offered as another version (an old one as newer, a
	// beta as a release) is refused.
	for _, v := range []string{"9.9.9", "1.2.0-beta.1"} {
		replay := up.manifest
		replay.Version = v
		if err := installUpdate(ctx, httpGet, replay, key, up.current, target, nil); err == nil || !strings.Contains(err.Error(), "signed") {
			t.Errorf("the archive of 1.2.0 as %s: %v", v, err)
		}
	}
	otherKey, _, _ := ed25519.GenerateKey(nil)
	if err := installUpdate(ctx, httpGet, up.manifest, base64.StdEncoding.EncodeToString(otherKey), up.current, target, nil); err == nil {
		t.Error("an update signed with another key was installed")
	}
	short := up.manifest
	short.Size++
	if err := installUpdate(ctx, httpGet, short, key, up.current, target, nil); err == nil || !strings.Contains(err.Error(), "bytes") {
		t.Errorf("wrong size: %v", err)
	}
	if b, _ := os.ReadFile(main); string(b) != "v1" {
		t.Errorf("a refused update changed main to %q", b)
	}
	// Its valid release signature alone is believed.
	pub, err := update.ParsePublicKey(key)
	if err != nil {
		t.Fatal(err)
	}
	file := update.File{App: packageIdentifier, Kind: "archive", Target: updateTarget(), Version: relOnly.Version}
	if err := download(ctx, httpGet, relOnly.URL, relOnly.Size, file, "", nil, signed{relOnly.Release, relOnly.Version, ""}, pub, filepath.Join(t.TempDir(), "archive"), nil); err != nil {
		t.Errorf("by the release signature alone: %v", err)
	}
}

// Channels: an app of a release is offered no beta unless its user chose
// prereleases; an app of a beta takes betas and the release after them.
// Redirects go to HTTPS only.
func TestUpdaterChannelsAndRedirects(t *testing.T) {
	ctx := context.Background()
	srv, key, _, _ := updateServer(t, "1.3.0-beta.1", "v2", "")
	feed := feedSource(srv.URL + "/update.json")
	if up, err := checkUpdate(ctx, feed, key, "1.2.0", false); up != nil || err != nil {
		t.Errorf("an app of a release offered a beta: %+v, %v", up, err)
	}
	if up, err := checkUpdate(ctx, feed, key, "1.2.0", true); up == nil || err != nil {
		t.Errorf("an app of a release that takes prereleases not offered the beta: %+v, %v", up, err)
	}
	if up, err := checkUpdate(ctx, feed, key, "1.3.0-alpha.2", false); up == nil || err != nil {
		t.Errorf("an app of a beta not offered a newer beta: %+v, %v", up, err)
	}
	srv2, key2, _, _ := updateServer(t, "1.3.0", "v2", "")
	if up, err := checkUpdate(ctx, feedSource(srv2.URL+"/update.json"), key2, "1.3.0-beta.4", false); up == nil || err != nil {
		t.Errorf("an app of a beta not offered the release: %+v, %v", up, err)
	}
	for _, c := range []struct {
		current, offered string
		pre, takes       bool
	}{
		{"0.1.0-beta.2", "0.1.0-beta.3", false, true},
		{"0.1.0", "0.1.1", false, true},
		{"0.1.0", "0.2.0-beta.1", false, false},
		{"0.1.0", "0.2.0-beta.1", true, true},
		{"0.2.0-beta.1", "0.1.1", true, false},
	} {
		if got := update.Takes(c.current, c.offered, c.pre); got != c.takes {
			t.Errorf("Takes(%s, %s, %t) = %t", c.current, c.offered, c.pre, got)
		}
	}
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/update.json", http.StatusFound)
	}))
	defer redirect.Close()
	if _, err := checkUpdate(ctx, feedSource(redirect.URL+"/update.json"), key, "1.0.0", false); err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Errorf("a redirect to plain HTTP: %v", err)
	}
}

func TestUpdaterDelta(t *testing.T) {
	ctx := context.Background()
	srv, key, m, requests := updateServer(t, "1.2.0", "v2, a bigger version", "1.1.9")
	up, err := checkUpdate(ctx, feedSource(srv.URL+"/update.json"), key, "1.1.9", false)
	if err != nil || len(up.manifest.Deltas) != 1 {
		t.Fatalf("checkUpdate = %+v, %v", up, err)
	}
	install := func(m update.Manifest, current string, corrupt bool) (progress [][2]int64) {
		t.Helper()
		target, main := installedApp(t)
		quit := runningApp(t)
		if corrupt {
			os.WriteFile(filepath.Join(target, "code"), newCode[:1000], 0o644)
		}
		err := installUpdate(ctx, httpGet, m, key, current, target, func(n, total int64) { progress = append(progress, [2]int64{n, total}) })
		if err != nil {
			t.Fatal(err)
		}
		quit()
		if b, _ := os.ReadFile(main); string(b) != "v2, a bigger version" {
			t.Errorf("after the update main = %q", b)
		}
		if b, _ := os.ReadFile(filepath.Join(target, "resource")); string(b) != "unchanged" {
			t.Errorf("after the update resource = %q", b)
		}
		if b, _ := os.ReadFile(filepath.Join(target, "code")); !bytes.Equal(b, newCode) {
			t.Error("after the update code is not the new one")
		}
		if leftovers := leftoversBeside(target); runtime.GOOS == "darwin" && len(leftovers) > 0 {
			t.Errorf("left behind: %q", leftovers)
		}
		return progress
	}
	delta := m.Deltas[0]

	// The delta of the running version is all it downloads.
	if delta.Size > m.Size/10 {
		t.Errorf("the delta takes %d bytes, the archive %d", delta.Size, m.Size)
	}
	if progress := install(up.manifest, up.current, false); progress[len(progress)-1] != [2]int64{delta.Size, delta.Size} {
		t.Errorf("progress = %v, want the delta's %d bytes", progress, delta.Size)
	}
	if requests("/app.delta") != 1 || requests("/app.tar.gz") != 0 {
		t.Errorf("downloaded the delta %d times and the archive %d", requests("/app.delta"), requests("/app.tar.gz"))
	}

	// An app that the delta was not made from gets the archive, and so do
	// other versions and deltas that are not signed.
	if progress := install(up.manifest, up.current, true); progress[len(progress)-1] != [2]int64{m.Size, m.Size} {
		t.Errorf("progress = %v, want the archive's %d bytes last", progress, m.Size)
	}
	if requests("/app.delta") != 2 || requests("/app.tar.gz") != 1 {
		t.Errorf("downloaded the delta %d times and the archive %d", requests("/app.delta"), requests("/app.tar.gz"))
	}
	install(up.manifest, "1.1.8", false)
	if requests("/app.delta") != 2 || requests("/app.tar.gz") != 2 {
		t.Errorf("downloaded the delta %d times and the archive %d", requests("/app.delta"), requests("/app.tar.gz"))
	}
	unsigned := up.manifest
	unsigned.Deltas = []update.Delta{delta}
	unsigned.Deltas[0].Signature2, unsigned.Deltas[0].Release = m.Signature2, m.Release // the archive's, not signed as a delta
	install(unsigned, up.current, false)
	if requests("/app.delta") != 3 || requests("/app.tar.gz") != 3 {
		t.Errorf("downloaded the delta %d times and the archive %d", requests("/app.delta"), requests("/app.tar.gz"))
	}
}

// leftoversBeside returns the hidden entries beside target that an update
// left, but for the previous version it keeps.
func leftoversBeside(target string) []string {
	all, _ := filepath.Glob(filepath.Join(filepath.Dir(target), ".*"))
	return slices.DeleteFunc(all, func(p string) bool { return p == previousDir(target) })
}

// An update keeps the version it replaced until the new one has started
// well: a start after a first start that did not prove itself puts it
// back and starts it, and one that proved itself deletes it.
func TestUpdaterRollback(t *testing.T) {
	ctx := context.Background()
	srv, key, _, _ := updateServer(t, "1.2.0", "v2", "")
	up, err := checkUpdate(ctx, feedSource(srv.URL+"/update.json"), key, "1.1.9", false)
	if err != nil || up == nil {
		t.Fatalf("checkUpdate = %+v, %v", up, err)
	}
	var started []string
	old := startRestored
	startRestored = func(target string) bool { started = append(started, target); return true }
	t.Cleanup(func() { startRestored = old })
	rolledBack := filepath.Join(t.TempDir(), "mygo-rolled-back")
	oldFile := rolledBackFile
	rolledBackFile = func() (string, error) { return rolledBack, nil }
	t.Cleanup(func() { rolledBackFile = oldFile })
	install := func() (target, main string) {
		t.Helper()
		target, main = installedApp(t)
		quit := runningApp(t)
		if err := installUpdate(ctx, httpGet, up.manifest, key, up.current, target, nil); err != nil {
			t.Fatal(err)
		}
		quit()
		if b, _ := os.ReadFile(main); string(b) != "v2" {
			t.Fatalf("after the update main = %q", b)
		}
		return target, main
	}

	// A first start that dies: the next start puts 1.1.9 back.
	target, main := install()
	prev := previousDir(target)
	if v, from, started, err := readPreviousMark(prev); v != "1.2.0" || started || err != nil || runtime.GOOS != "darwin" && from != "1.1.9" {
		t.Fatalf("the mark is %q from %q, %v, %v", v, from, started, err)
	}
	if checkUpdatedStart(target, "1.1.9") {
		t.Error("another version judged the update")
	}
	if checkUpdatedStart(target, "1.2.0") {
		t.Fatal("the first start was rolled back")
	}
	if v, from, started, _ := readPreviousMark(prev); !started || v != "1.2.0" || runtime.GOOS != "darwin" && from != "1.1.9" {
		t.Errorf("the mark of the first start is %q from %q, started %v", v, from, started)
	}
	// While the first start runs, another start goes on.
	if checkUpdatedStart(target, "1.2.0") || len(started) != 0 {
		t.Fatal("a start while the first one ran was rolled back")
	}
	firstStart.Lock()
	firstStart.lock.Close() // the first start ends without proving itself
	firstStart.lock = nil
	firstStart.Unlock()
	if !checkUpdatedStart(target, "1.2.0") || len(started) != 1 || started[0] != target {
		t.Fatalf("a start after a first one that died started %q", started)
	}
	// 1.2.0 is offered no more, only a newer version, and the app is told
	// once.
	if !skipsUpdate("1.2.0") || !skipsUpdate("1.1.9") || skipsUpdate("1.2.1") {
		t.Error("Check skips other versions than those up to the one put back")
	}
	if v := Updater.RolledBack(); v != "1.2.0" {
		t.Errorf("RolledBack = %q", v)
	}
	if v := Updater.RolledBack(); v != "" {
		t.Errorf("RolledBack told again: %q", v)
	}
	if !skipsUpdate("1.2.0") {
		t.Error("telling the app forgot the version")
	}
	if b, _ := os.ReadFile(main); string(b) != "v1" {
		t.Errorf("after the rollback main = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(target, "code")); !bytes.Equal(b, oldCode) {
		t.Error("after the rollback code is not the old one")
	}
	if _, err := os.Stat(prev); err == nil {
		t.Error("the previous version is still kept")
	}
	if left := leftoversBeside(target); len(left) > 0 {
		t.Errorf("left behind: %q", left)
	}
	if runtime.GOOS != "darwin" {
		if b, _ := os.ReadFile(filepath.Join(target, update.FileList)); len(b) > 0 {
			t.Errorf("the list of the files of 1.2.0 stayed: %q", b)
		}
	}

	// A first start that proved itself: the previous version goes.
	target, main = install()
	prev = previousDir(target)
	if checkUpdatedStart(target, "1.2.0") {
		t.Fatal("the first start was rolled back")
	}
	Updater.ConfirmStart() // as its first window shows
	if _, err := os.Stat(prev); err == nil {
		t.Error("the previous version is kept after the update proved itself")
	}
	Updater.ConfirmStart() // and as it quits: nothing left to do
	confirmUpdate(target, "1.2.0")
	if _, err := os.Stat(prev); err == nil {
		t.Error("the previous version is kept after the update proved itself")
	}
	deletingPrevious.Wait()
	if aside, _ := filepath.Glob(prev + ".old-*"); len(aside) > 0 {
		t.Errorf("the previous version moved aside stayed: %q", aside)
	}
	// What an app that quit before it finished deleting left goes at the
	// next start.
	aside := prev + ".old-1"
	if err := os.MkdirAll(filepath.Join(aside, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	removeConfirmedLeftovers(target)
	if _, err := os.Stat(aside); err == nil {
		t.Error("removeConfirmedLeftovers left a previous version moved aside")
	}
	if checkUpdatedStart(target, "1.2.0") || len(started) != 1 {
		t.Error("a start after one that proved itself was rolled back")
	}
	if b, _ := os.ReadFile(main); string(b) != "v2" {
		t.Errorf("main = %q", b)
	}
}

// The first start of an update proves itself when a window of the app
// shows: not as it is made hidden.
func TestUpdaterProvesOnShow(t *testing.T) {
	ctx := context.Background()
	srv, key, _, _ := updateServer(t, "1.2.0", "v2", "")
	up, err := checkUpdate(ctx, feedSource(srv.URL+"/update.json"), key, "1.1.9", false)
	if err != nil || up == nil {
		t.Fatalf("checkUpdate = %+v, %v", up, err)
	}
	target, _ := installedApp(t)
	quit := runningApp(t)
	if err := installUpdate(ctx, httpGet, up.manifest, key, up.current, target, nil); err != nil {
		t.Fatal(err)
	}
	quit()
	prev := previousDir(target)
	if checkUpdatedStart(target, "1.2.0") {
		t.Fatal("the first start was rolled back")
	}
	t.Cleanup(func() { confirmUpdate(target, "1.2.0"); deletingPrevious.Wait() })
	t.Cleanup(watchFirstStart())

	w, _ := testWindow(t, WindowOptions{Hidden: true})
	onMain(func() {})
	if _, err := os.Stat(prev); err != nil {
		t.Fatalf("a hidden window proved the start: %v", err)
	}
	w.Show()
	onMain(func() {})
	deletingPrevious.Wait()
	if _, err := os.Stat(prev); err == nil {
		t.Error("the previous version is kept after the first window showed")
	}
	if aside, _ := filepath.Glob(prev + ".old-*"); len(aside) > 0 {
		t.Errorf("the previous version moved aside stayed: %q", aside)
	}
}

// runningApp stands in for the app that installUpdate updates on macOS,
// where the update waits for the app to exit: quit ends it and returns once
// the update is in place.
func runningApp(t *testing.T) (quit func()) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		return func() {}
	}
	app := exec.Command("/bin/sleep", "60")
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	old := appPid
	appPid = app.Process.Pid
	t.Cleanup(func() { appPid = old })
	return func() {
		t.Helper()
		app.Process.Kill()
		app.Wait()
		p := pendingUpdate.Swap(nil)
		if p == nil {
			t.Fatal("no update staged")
		}
		if err := p.helper.Wait(); err != nil {
			t.Fatal(err)
		}
	}
}

// On macOS the bundle of the running app stays in place until the app has
// exited: moving it away took the app's Dock tile with it, and the
// relaunched version got a second tile.
func TestUpdaterWaitsForTheAppToExit(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only macOS waits for the app to exit")
	}
	ctx := context.Background()
	srv, key, _, _ := updateServer(t, "1.2.0", "v2", "")
	up, err := checkUpdate(ctx, feedSource(srv.URL+"/update.json"), key, "1.1.9", false)
	if err != nil {
		t.Fatal(err)
	}
	target, main := installedApp(t)
	quit := runningApp(t)
	if err := installUpdate(ctx, httpGet, up.manifest, key, up.current, target, nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if b, _ := os.ReadFile(main); string(b) != "v1" {
		t.Errorf("while the app runs main = %q", b)
	}
	quit()
	if b, _ := os.ReadFile(main); string(b) != "v2" {
		t.Errorf("after the app exited main = %q", b)
	}
	if leftovers := leftoversBeside(target); len(leftovers) > 0 {
		t.Errorf("left behind: %q", leftovers)
	}
}

func TestUpdaterWaitsForOpenFiles(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows keeps open files from being renamed")
	}
	ctx := context.Background()
	srv, key, _, _ := updateServer(t, "1.2.0", "v2", "")
	up, err := checkUpdate(ctx, feedSource(srv.URL+"/update.json"), key, "1.1.9", false)
	if err != nil {
		t.Fatal(err)
	}
	target, main := installedApp(t)
	// Open main as antivirus software does to scan it: Go opens files
	// without sharing their deletion, which renaming needs.
	f, err := os.Open(main)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	time.AfterFunc(500*time.Millisecond, func() { f.Close() })
	if err := installUpdate(ctx, httpGet, up.manifest, key, up.current, target, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(main); string(b) != "v2" {
		t.Errorf("after the update main = %q", b)
	}
}

func TestUpdaterPrereleases(t *testing.T) {
	t.Cleanup(func() { Updater.SetPrereleases(false) })
	if Updater.Prereleases() {
		t.Error("prereleases are on at launch")
	}
	// Check may run on another goroutine.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 100 {
			Updater.Prereleases()
		}
	}()
	Updater.SetPrereleases(true)
	<-done
	if !Updater.Prereleases() {
		t.Error("SetPrereleases(true) did not turn them on")
	}
	Updater.SetPrereleases(false)
	if Updater.Prereleases() {
		t.Error("SetPrereleases(false) did not turn them off")
	}
}

// TestUpdaterBetaChannel checks the releases' feed and, with prereleases,
// the beta channel's of updates.prereleases too, offering the newer.
func TestUpdaterBetaChannel(t *testing.T) {
	ctx := context.Background()
	key := base64.StdEncoding.EncodeToString(make([]byte, ed25519.PublicKeySize))
	// The version of each channel's manifest, "" for none (404); a status
	// other than 200 fails it.
	var mu sync.Mutex
	versions := map[string]string{}
	status := map[string]int{}
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, r.URL.Path)
		if s := status[r.URL.Path]; s != 0 && s != http.StatusOK {
			http.Error(w, "down", s)
			return
		}
		v := versions[r.URL.Path]
		if v == "" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `{"version": %q, "url": "https://example.com/app-%s.tar.gz", "size": 1, "signature": "sig", "signature2": "sig2"}`, v, v)
	}))
	defer srv.Close()
	defer updatehttp.SetRetries([]time.Duration{time.Millisecond, time.Millisecond})()
	feeds := channelFeeds{srv.URL + "/app/update.json", srv.URL + "/app/beta/update.json"}
	set := func(release, beta string, betaStatus int) {
		mu.Lock()
		versions["/app/update.json"], versions["/app/beta/update.json"] = release, beta
		status["/app/beta/update.json"] = betaStatus
		asked = nil
		mu.Unlock()
	}
	for _, c := range []struct {
		release, beta string
		betaStatus    int
		current       string
		pre           bool
		want          string // a version, "" for up to date, or "error: …"
	}{
		// A fix published after a beta of the next version.
		{"1.2.1", "1.3.0-beta.2", 200, "1.2.0", false, "1.2.1"},
		{"1.2.1", "1.3.0-beta.2", 200, "1.2.0", true, "1.3.0-beta.2"},
		{"1.2.1", "1.3.0-beta.2", 200, "1.3.0-beta.1", true, "1.3.0-beta.2"},
		{"1.2.1", "1.3.0-beta.2", 200, "1.3.0-beta.2", true, ""},
		// Never back to 1.2.1.
		{"1.2.1", "1.3.0-beta.2", 200, "1.3.0-beta.1", false, ""},
		// The newer of the two, whichever channel's manifest names it.
		{"1.3.0", "1.3.0-beta.2", 200, "1.3.0-beta.1", true, "1.3.0"},
		{"1.3.0", "1.3.0", 200, "1.3.0-beta.2", false, "1.3.0"},
		// The beta channel down or empty: the releases'.
		{"1.3.0", "", 200, "1.2.0", true, "1.3.0"},
		{"1.3.0", "1.3.0", 502, "1.2.0", true, "1.3.0"},
		// Only betas yet: the releases' feed has nothing published, which
		// is up to date without prereleases.
		{"", "0.1.0-beta.2", 200, "0.1.0-beta.1", true, "0.1.0-beta.2"},
		{"", "0.1.0-beta.2", 200, "0.1.0-beta.1", false, ""},
		{"", "", 200, "0.1.0-beta.1", true, ""},
		// Nothing published and the beta channel down: its error.
		{"", "", 502, "0.1.0-beta.1", true, "error: 502"},
	} {
		set(c.release, c.beta, c.betaStatus)
		up, err := checkUpdate(ctx, feeds, key, c.current, c.pre)
		got := ""
		switch {
		case err != nil:
			got = "error: " + err.Error()
		case up != nil:
			got = up.Version
		}
		if got != c.want && !(strings.HasPrefix(c.want, "error: ") && strings.HasPrefix(got, "error: ") && strings.Contains(got, strings.TrimPrefix(c.want, "error: "))) {
			t.Errorf("releases %q, beta %q (%d), from %s, prereleases %t: %s, want %s", c.release, c.beta, c.betaStatus, c.current, c.pre, got, c.want)
		}
		mu.Lock()
		if !c.pre && slices.ContainsFunc(asked, func(p string) bool { return strings.Contains(p, "/beta/") }) {
			t.Errorf("read the beta channel without prereleases: %v", asked)
		}
		mu.Unlock()
	}
}

func TestUpdaterConfigured(t *testing.T) {
	feed, key := packageUpdateFeed, packageUpdateKey
	defer func() { packageUpdateFeed, packageUpdateKey = feed, key }()
	packageUpdateFeed, packageUpdateKey = "", ""
	if Updater.Configured() {
		t.Error("configured without a feed")
	}
	packageUpdateFeed = "https://example.com/update.json"
	if Updater.Configured() {
		t.Error("configured without a key")
	}
	packageUpdateKey = "k"
	if !Updater.Configured() {
		t.Error("not configured with a feed and a key")
	}
}

// errSource fails with err.
type errSource struct{ err error }

func (s errSource) Manifest(context.Context, bool) (io.ReadCloser, error) { return nil, s.err }
func (s errSource) Open(context.Context, string) (io.ReadCloser, error)   { return nil, s.err }

// testSource serves the update of updateServer as an update service of the
// app's own could: its manifest names the files by ids that only Open
// knows, and Open reads them from srv with a client of its own.
type testSource struct {
	srv *httptest.Server
	m   update.Manifest
	// pre holds the prereleases argument of each call of Manifest, and
	// opened the URL of each call of Open.
	pre    []bool
	opened []string
}

func (s *testSource) Manifest(ctx context.Context, pre bool) (io.ReadCloser, error) {
	s.pre = append(s.pre, pre)
	b, err := json.Marshal(s.m)
	return io.NopCloser(bytes.NewReader(b)), err
}

func (s *testSource) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	s.opened = append(s.opened, url)
	name, ok := strings.CutPrefix(url, "service:")
	if !ok {
		return nil, fmt.Errorf("%s is not a file of the service", url)
	}
	resp, err := s.srv.Client().Get(s.srv.URL + "/" + name)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

func TestUpdaterSource(t *testing.T) {
	ctx := context.Background()
	srv, key, m, requests := updateServer(t, "1.2.0", "v2", "")
	// httpGet refuses this URL: only the source can download it.
	m.URL = "service:app.tar.gz"
	src := &testSource{srv: srv, m: m}
	up, err := checkUpdate(ctx, src, key, "1.1.9", true)
	if err != nil || up == nil || up.Version != "1.2.0" || up.Notes != "- Faster" {
		t.Fatalf("checkUpdate = %+v, %v", up, err)
	}
	if len(src.pre) != 1 || !src.pre[0] || requests("/update.json") != 0 {
		t.Errorf("Manifest got prereleases %v, and the feed was read %d times", src.pre, requests("/update.json"))
	}

	target, main := installedApp(t)
	quit := runningApp(t)
	if err := installUpdate(ctx, up.source.Open, up.manifest, key, up.current, target, nil); err != nil {
		t.Fatal(err)
	}
	quit()
	if b, _ := os.ReadFile(main); string(b) != "v2" {
		t.Errorf("after the update main = %q", b)
	}
	if len(src.opened) != 1 || src.opened[0] != "service:app.tar.gz" || requests("/app.tar.gz") != 1 {
		t.Errorf("opened %q, and the archive was downloaded %d times", src.opened, requests("/app.tar.gz"))
	}

	// A source's updates are checked as the feed's: Check refuses one that
	// is not signed, and Install one that is signed badly, which changes
	// nothing.
	src.m.Signature2, src.m.Release = "", ""
	if up, err := checkUpdate(ctx, src, key, "1.1.9", false); err == nil {
		t.Errorf("an unsigned update was offered: %+v", up)
	}
	src.m.Signature2 = base64.StdEncoding.EncodeToString(make([]byte, 64))
	up, err = checkUpdate(ctx, src, key, "1.1.9", false)
	if err != nil || up == nil {
		t.Fatalf("checkUpdate = %+v, %v", up, err)
	}
	target, main = installedApp(t)
	if err := installUpdate(ctx, up.source.Open, up.manifest, key, up.current, target, nil); err == nil || !strings.Contains(err.Error(), "signed") {
		t.Errorf("bad signature: %v", err)
	}
	if b, _ := os.ReadFile(main); string(b) != "v1" {
		t.Errorf("a refused update changed main to %q", b)
	}

	// SetSource sets the source that Check reads, and nil the feed again.
	t.Cleanup(func() { Updater.SetSource(nil) })
	Updater.SetSource(src)
	if s := updateSource.Load(); s == nil || *s != UpdateSource(src) {
		t.Error("SetSource did not set the source")
	}
	Updater.SetSource(nil)
	if updateSource.Load() != nil {
		t.Error("SetSource(nil) did not restore the feed")
	}
}

// cancelBeforeCommit observes the fully extracted native payload, so cancellation
// happens after verification/extraction and before the replacement boundary.
type cancelBeforeCommit struct {
	context.Context
	parent   string
	observed bool
}

func (c *cancelBeforeCommit) Err() error {
	matches, _ := filepath.Glob(filepath.Join(c.parent, ".*.update-*", "app", "*"))
	for _, path := range matches {
		if filepath.Base(path) == "main" || strings.HasSuffix(path, ".app") {
			c.observed = true
			return context.Canceled
		}
	}
	return nil
}

func TestUpdaterCanceledBeforeCommit(t *testing.T) {
	for _, delta := range []bool{false, true} {
		t.Run(fmt.Sprint("delta=", delta), func(t *testing.T) {
			from := ""
			if delta {
				from = "1.1.9"
			}
			_, key, manifest, _ := updateServer(t, "1.2.0", "new version", from)
			target, main := installedApp(t)
			ctx := &cancelBeforeCommit{Context: context.Background(), parent: filepath.Dir(target)}
			err := installUpdate(ctx, httpGet, manifest, key, "1.1.9", target, nil)
			if !ctx.observed || !errors.Is(err, context.Canceled) {
				t.Fatalf("commit cancellation: observed=%v, err=%v", ctx.observed, err)
			}
			content, err := os.ReadFile(main)
			if err != nil || string(content) != "v1" {
				t.Fatalf("canceled update replaced installation: %q, %v", content, err)
			}
		})
	}
}

// TestWorkPattern checks that an app at the root of a drive or share, as
// D:\, unpacks its update next to it (#1529).
func TestWorkPattern(t *testing.T) {
	roots := []string{string(filepath.Separator), "."}
	if runtime.GOOS == "windows" {
		roots = append(roots, `D:\`, `\\server\share\`)
	}
	for _, target := range roots {
		pattern := workPattern(target)
		if strings.ContainsFunc(pattern, func(r rune) bool { return r < 0x80 && os.IsPathSeparator(uint8(r)) }) {
			t.Errorf("workPattern(%q) = %q, which holds a separator", target, pattern)
		}
	}
	if got, want := workPattern(filepath.Join(t.TempDir(), "MyApp")), ".MyApp.update-"; got != want {
		t.Errorf("workPattern of an app in a folder = %q, want %q", got, want)
	}
	// The pattern makes a directory next to a root.
	dir, err := os.MkdirTemp(t.TempDir(), workPattern(string(filepath.Separator)))
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(dir)
}

// TestRelaunchArguments: Relaunch's arguments replace those the app
// started with, and reach the new instance however it is started: by
// itself, through Launch Services, after a staged update on macOS, and
// under mygo dev.
func TestRelaunchArguments(t *testing.T) {
	args := []string{"--reason", "it's an update", "a b", `$HOME "quoted" \ back`, "line\nbreak", ""}
	onMain(func() {
		if got := relaunchArguments(); !slices.Equal(got, os.Args[1:]) {
			t.Errorf("without arguments: %q, want the app's %q", got, os.Args[1:])
		}
		App.relaunchArgs = args
		defer func() { App.relaunchArgs = nil }()
		if got := relaunchArguments(); !slices.Equal(got, args) {
			t.Errorf("with arguments: %q", got)
		}
	})

	if got := openArgs("/A.app", nil); !slices.Equal(got, []string{"/A.app"}) {
		t.Errorf("open without arguments: %q", got)
	}
	if got := openArgs("/A.app", args); !slices.Equal(got, append([]string{"/A.app", "--args"}, args...)) {
		t.Errorf("open with arguments: %q", got)
	}

	dev := strings.Split(string(devRelaunchData(args)), "\x00")
	if !slices.Equal(dev[:len(dev)-1], args) {
		t.Errorf("for mygo dev: %q", dev)
	}

	if runtime.GOOS == "windows" {
		return
	}
	// The script that installs a staged update opens the app with the
	// arguments of open that the relaunch file sets, as Relaunch wrote
	// them once the update was staged. It prints them here.
	dir := t.TempDir()
	target, bundle, work := filepath.Join(dir, "A.app"), filepath.Join(dir, "new", "A.app"), filepath.Join(dir, "work")
	for _, d := range []string{target, bundle, work} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(work, "relaunch"), []byte(setArgs(openArgs(target, args))), 0o644); err != nil {
		t.Fatal(err)
	}
	exited := exec.Command("/bin/sh", "-c", "exit 0")
	if err := exited.Run(); err != nil {
		t.Fatal(err)
	}
	script := strings.NewReplacer(
		"exec /usr/bin/open", `printf '%s\0'`,
		"/usr/bin/open", `printf '%s\0'`,
		// The app runs as soon as it was opened.
		"/bin/ps -xww -o comm=", `printf '%s\n' "$target/Contents/MacOS/A"`,
	).Replace(installAfterExit)
	out, err := exec.Command("/bin/sh", "-c", script, "mygo-update", strconv.Itoa(exited.Process.Pid), target, bundle, work).Output()
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(string(out), "\x00")
	if want := openArgs(target, args); !slices.Equal(got[:len(got)-1], want) {
		t.Errorf("the update opened the app with %q, want %q", got, want)
	}
	if _, err := os.Stat(work); !os.IsNotExist(err) {
		t.Error("the update left its work")
	}
}

// TestRelaunchedApp is no test: it is the app that the open of
// TestUpdaterOpensTheAppAgain starts, which runs until it is killed.
func TestRelaunchedApp(t *testing.T) {
	if os.Getenv("MYGO_TEST_RELAUNCHED_APP") == "" {
		t.Skip("run by TestUpdaterOpensTheAppAgain")
	}
	time.Sleep(time.Minute)
}

// Launch Services sometimes reports that it opened an app that has just
// exited and starts nothing: the helper of a staged update opens the app
// once more when it does not run, and only then.
func TestUpdaterOpensTheAppAgain(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only macOS opens the app through Launch Services")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name   string
		starts int // the open that starts the app
		delay  string
		opens  int
	}{
		{"starts at once", 1, "0", 1},
		{"starts late", 1, "0.5", 1},
		{"starts nothing", 2, "0", 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			// A name that a pattern, or a locale, would read otherwise.
			target, bundle, work := filepath.Join(dir, "Ứng dụng [b].app"), filepath.Join(dir, "new", "A.app"), filepath.Join(dir, "work")
			for _, d := range []string{target, filepath.Join(bundle, "Contents", "MacOS"), work} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(exe, filepath.Join(bundle, "Contents", "MacOS", "main")); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(work, "relaunch"), []byte(setArgs(openArgs(target, nil))), 0o644); err != nil {
				t.Fatal(err)
			}
			// It notes each call, and starts the app in the background
			// on the one that is to.
			open, opened, pid := filepath.Join(dir, "open"), filepath.Join(dir, "opened"), filepath.Join(dir, "pid")
			if err := os.WriteFile(open, []byte(`#!/bin/sh
echo "$1" >>"$OPENED"
if [ $(($(wc -l <"$OPENED"))) = "$STARTS" ]; then
	(sleep "$DELAY"; exec "$1/Contents/MacOS/main" -test.run='^TestRelaunchedApp$') >/dev/null 2>&1 &
	echo $! >"$PIDFILE"
fi
`), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				b, _ := os.ReadFile(pid)
				if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
					if p, err := os.FindProcess(n); err == nil {
						_ = p.Kill()
					}
				}
			})
			exited := exec.Command("/bin/sh", "-c", "exit 0")
			if err := exited.Run(); err != nil {
				t.Fatal(err)
			}
			script := strings.ReplaceAll(installAfterExit, "/usr/bin/open", "'"+open+"'")
			helper := exec.Command("/bin/sh", "-c", script, "mygo-update", strconv.Itoa(exited.Process.Pid), target, bundle, work, filepath.Join(dir, "previous"), "1.2.0")
			// As an app that the Dock started: without a locale.
			helper.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "MYGO_TEST_RUNTIME_DIR=" + dir, "MYGO_TEST_RELAUNCHED_APP=1", "OPENED=" + opened, "PIDFILE=" + pid, "STARTS=" + strconv.Itoa(tt.starts), "DELAY=" + tt.delay}
			if out, err := helper.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			b, _ := os.ReadFile(opened)
			if want := strings.Repeat(target+"\n", tt.opens); string(b) != want {
				t.Errorf("opened %q, want %q", b, want)
			}
		})
	}
}

func saveUpdateBuild() (feed, key, exe string) {
	return packageUpdateFeed, packageUpdateKey, startExe
}

func restoreUpdateBuild(feed, key, exe string) {
	packageUpdateFeed, packageUpdateKey, startExe = feed, key, exe
}

func TestCleanUpdateLeftoversKeepsLookAlikesOfABuildWithoutUpdates(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("darwin's updater leaves no entries of this shape to clean")
	}
	dir := t.TempDir()
	foreign := filepath.Join(dir, ".notes.old-backup")
	if err := os.WriteFile(foreign, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, ".folder.old-1234", "nested")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "sentinel.txt"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	feed, key, exe := saveUpdateBuild()
	defer restoreUpdateBuild(feed, key, exe)
	packageUpdateFeed, packageUpdateKey, startExe = "", "", filepath.Join(dir, "app")
	cleanUpdateLeftovers()
	if _, err := os.Stat(foreign); err != nil {
		t.Fatalf("the unrelated file beside the executable was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".folder.old-1234", "nested", "sentinel.txt")); err != nil {
		t.Fatalf("the unrelated folder beside the executable was removed: %v", err)
	}
}

func TestCleanUpdateLeftoversRemovesTheLeftoversOfABuildWithUpdates(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("darwin's updater leaves no entries of this shape to clean")
	}
	dir := t.TempDir()
	write := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	gone := []string{
		write(".notes.old-1234"),
		filepath.Dir(write(filepath.Join(".lib.old-99", "nested", "sentinel.txt"))),
	}
	kept := []string{
		write(".notes.old-backup"),
		write(".notes.old-" + strconv.Itoa(os.Getpid())), // this process's own, mid-update
		write("notes.old-1234"),
		write(".notes.old-"),
	}
	feed, key, exe := saveUpdateBuild()
	defer restoreUpdateBuild(feed, key, exe)
	packageUpdateFeed, packageUpdateKey, startExe = "https://updates.example/feed", "key", filepath.Join(dir, "app")
	cleanUpdateLeftovers()
	for _, p := range gone {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("the update leftover %s stayed: %v", filepath.Base(p), err)
		}
	}
	for _, p := range kept {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was removed: %v", filepath.Base(p), err)
		}
	}
}

func TestIsUpdateLeftover(t *testing.T) {
	for name, want := range map[string]bool{
		".app.exe.old-1234":  true,
		".lib.so.old-7":      true,
		".app.exe.old-42":    false, // the running process's
		".notes.old-backup":  false,
		".notes.old-12a":     false,
		".notes.old-":        false,
		".notes.old":         false,
		"notes.old-1234":     false,
		"..old-1234":         false,
		".old-1234":          false,
		".x.old-12345678901": false,
	} {
		if got := isUpdateLeftover(name, 42); got != want {
			t.Errorf("isUpdateLeftover(%q) = %v, want %v", name, got, want)
		}
	}
}

// A feed still serving a release of an earlier MyGo, signed without
// signature2, has nothing newer for the app: checking finds it up to
// date. Its newer releases need signature2.
func TestCheckUpdateLegacyManifest(t *testing.T) {
	src := &testSource{m: update.Manifest{Version: "0.2.9", URL: "https://example.com/a.tar.gz", Signature: "legacy"}}
	for _, current := range []string{"0.2.9", "0.2.10-beta.1", "0.2.10"} {
		if up, err := checkUpdate(t.Context(), src, "", current, false); up != nil || err != nil {
			t.Errorf("running %s: checkUpdate = %+v, %v; want up to date", current, up, err)
		}
	}
	if up, err := checkUpdate(t.Context(), src, "", "0.2.8", false); up != nil || err == nil || !strings.Contains(err.Error(), "signature2") {
		t.Errorf("running 0.2.8: checkUpdate = %+v, %v; want an error naming signature2", up, err)
	}
}
