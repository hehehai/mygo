package ui

import (
	"strings"
	"sync"
	"testing"
	"time"
)

func TestFrameStatsSetting(t *testing.T) {
	for _, tc := range []struct {
		v         string
		threshold time.Duration
		on        bool
	}{
		{"", 0, false},
		{"0", 0, false},
		{"off", 0, false},
		{"1", 8 * time.Millisecond, true},
		{"true", 8 * time.Millisecond, true},
		{"4", 4 * time.Millisecond, true},
		{"16.5", 16500 * time.Microsecond, true},
		{"all", 0, true},
		{"fast", 8 * time.Millisecond, true},
	} {
		threshold, on := frameStatsSetting(tc.v)
		if threshold != tc.threshold || on != tc.on {
			t.Errorf("MYGO_FRAME_STATS=%q: %v, %v; want %v, %v", tc.v, threshold, on, tc.threshold, tc.on)
		}
	}
}

func TestFrameStats(t *testing.T) {
	var logged []string
	defer func(f func(...any)) { frameLog = f }(frameLog)
	frameLog = func(v ...any) { logged = append(logged, v[0].(string)) }

	clicked := false
	tt := coreNewTester(func(c *context) {
		if coreButton(c, "Go").Clicked() {
			clicked = true
		}
		coreText(c, "Hello")
	}, 200, 100)
	tt.rt.stats = newFrameStats(0)
	if err := tt.Click("Go"); err != nil || !clicked {
		t.Fatal(err, clicked)
	}
	if len(logged) == 0 {
		t.Fatal("no frame logged")
	}
	line := logged[len(logged)-1]
	for _, want := range []string{"build ", "layout ", "paint ", "present ", "(drawn in memory)", "allocations", "KB", "text layouts"} {
		if !strings.Contains(line, want) {
			t.Errorf("%q lacks %q", line, want)
		}
	}
	// Frames under the threshold are not logged.
	logged = nil
	tt.rt.stats = newFrameStats(time.Hour)
	tt.Frame()
	if len(logged) > 0 {
		t.Errorf("a fast frame logged %q", logged)
	}
}

func TestNewTesterConcurrent(t *testing.T) {
	const workers = 8
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			<-start
			for j := 0; j < 4; j++ {
				tt := NewTesterWith(func(c *Context) {
					Column(c).Children(func() {
						Text(c, "Hello")
						Button(c, "Go")
					})
				}, 200, 100, TesterOptions{Dark: id%2 == 1})
				if !tt.HasText("Hello") {
					t.Errorf("missing rendered text")
				}
			}
		}(i)
	}
	close(start)
	wg.Wait()
}

func TestNewTesterConcurrentLazyFeatures(t *testing.T) {
	const workers = 8
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			<-start
			for j := 0; j < 4; j++ {
				if id%2 == 0 {
					tt := NewTester(func(c *Context) {
						Scroll(c).Size(200, 100).Children(func() {
							Box(c).Size(80, 40).Children(func() {
								Text(c, "Plain")
							})
						})
					}, 200, 100)
					if !tt.HasText("Plain") {
						t.Errorf("missing plain text")
					}
					continue
				}
				var refresh RefreshState
				tt := NewTester(func(c *Context) {
					Scroll(c).Size(200, 100).ScrollSnap(SnapMandatory).PullToRefresh(&refresh)
					Box(c).Size(160, 80).Opacity(0.5).ZIndex(1).MaximizeButton().Children(func() {
						Text(c, "Styled").
							TextStroke(1, RGB(255, 0, 0)).
							TextShadow(0, 1, 2, RGB(0, 0, 0)).
							ContentTransition(ContentTransition{Morph: true})
					})
				}, 200, 100)
				if !tt.HasText("Styled") {
					t.Errorf("missing styled text")
				}
			}
		}(i)
	}
	close(start)
	wg.Wait()
}

func TestFrameStatsCacheEnv(t *testing.T) {
	t.Run("unset", func(t *testing.T) {
		t.Setenv("MYGO_FRAME_STATS", "")
		var cache frameStatsCache
		const workers = 8
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				if threshold, on := cache.get(); threshold != 0 || on {
					t.Errorf("got (%v, %v), want (0, false)", threshold, on)
				}
			}()
		}
		close(start)
		wg.Wait()
	})
	t.Run("set_after_init", func(t *testing.T) {
		t.Setenv("MYGO_FRAME_STATS", "4")
		var cache frameStatsCache
		const workers = 8
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				if threshold, on := cache.get(); threshold != 4*time.Millisecond || !on {
					t.Errorf("got (%v, %v), want (4ms, true)", threshold, on)
				}
			}()
		}
		close(start)
		wg.Wait()
	})
}
