package ui

import (
	"sync"
	"testing"

	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/style"
)

// TestRenderConcurrent verifies that concurrent off-thread ui.Render calls
// (such as Inboxly's background logo rasterization) do not race on global
// ui.current / ui.top / reactive runtime state and panic with
// "slice bounds out of range" in ui.pop.
func TestRenderConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				img := Render(func() {
					Box().Style(style.Width(32), style.Height(32), style.Background(style.RGB(200, 100, 50))).Children(func() {
						Row().Children(func() {
							Dynamic(func() {
								Text("logo")
							})
						})
					})
				}, 32, 32, 1)
				if img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
					t.Errorf("Render size = %v, want 32x32", img.Bounds())
				}
			}
		}()
	}
	wg.Wait()
}

// TestRenderOffThreadWithMainLoop simulates App.Run's main loop running
// window frames with nested Dynamic views while background goroutines call
// ui.Render concurrently via surface.RunOnMain.
func TestRenderOffThreadWithMainLoop(t *testing.T) {
	queue := make(chan func(), 64)
	prev := surface.RunOnMain
	surface.RunOnMain = func(fn func()) bool {
		done := make(chan struct{})
		queue <- func() {
			defer close(done)
			fn()
		}
		<-done
		return true
	}
	t.Cleanup(func() { surface.RunOnMain = prev })

	rev := NewSignal(0)
	tt := NewTester(func() {
		Column().Children(func() {
			Dynamic(func() {
				_ = rev.Get()
				Row().Children(func() {
					Dynamic(func() {
						Text("row")
					})
				})
			})
		})
	}, 200, 200)

	var wg sync.WaitGroup
	doneBg := make(chan struct{})
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 15 {
				img := Render(func() {
					Box().Style(style.Width(16), style.Height(16), style.Background(style.RGB(10, 20, 30)))
				}, 16, 16, 1)
				if img.Bounds().Dx() != 16 {
					t.Errorf("Render width = %d, want 16", img.Bounds().Dx())
				}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(doneBg)
	}()

	// Main-thread loop: alternate window frames and queued main-thread work.
	for i := 0; ; i++ {
		select {
		case <-doneBg:
			return
		case fn := <-queue:
			fn()
		default:
			rev.Set(i)
			tt.Frame()
		}
	}
}

// TestRenderNestedInView verifies that calling ui.Render directly from inside
// an active view/Dynamic on the main thread does not deadlock or corrupt the
// outer ui.current stack.
func TestRenderNestedInView(t *testing.T) {
	var rendered int
	tt := NewTester(func() {
		Column().Children(func() {
			Dynamic(func() {
				img := Render(func() {
					Box().Style(style.Width(24), style.Height(24), style.Background(style.RGB(100, 150, 200)))
				}, 24, 24, 1)
				if img.Bounds().Dx() == 24 {
					rendered++
				}
				Text("after nested render")
			})
		})
	}, 200, 100)
	if rendered != 1 || !tt.HasText("after nested render") {
		t.Fatalf("nested Render: rendered=%d texts=%q", rendered, tt.Texts())
	}
}
