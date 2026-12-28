package statusbar

import (
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// newTestStatusBar returns a StatusBar whose application
// renders into an in-memory screen.
func newTestStatusBar(t *testing.T) *StatusBar {
	t.Helper()

	screen := tcell.NewSimulationScreen("")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}

	app := tview.NewApplication()
	app.SetScreen(screen)

	go func() {
		_ = app.Run()
	}()
	t.Cleanup(app.Stop)

	return NewStatusBar(app)
}

// TestDoneLoadingWithoutStart covers the old panic: a Done without
// a running load must be a no-op instead of crashing the program.
func TestDoneLoadingWithoutStart(t *testing.T) {
	sb := newTestStatusBar(t)

	sb.DoneLoading()
	sb.DoneLoading()
}

// TestStartDoneImmediately covers the spawn gap: Done right after
// Start, before the animation goroutine has even parked in its select.
func TestStartDoneImmediately(t *testing.T) {
	sb := newTestStatusBar(t)

	sb.StartLoading("test")
	sb.DoneLoading()
}

// TestRestartLoad covers starting a new load while another is still
// running: the previous animation must stop and the state must stay
// consistent.
func TestRestartLoad(t *testing.T) {
	sb := newTestStatusBar(t)

	sb.StartLoading("first")
	sb.StartLoading("second")
	sb.DoneLoading()
}

// TestLabelFinalizes checks the end state: after Done, the animation
// stops and the message is shown.
func TestLabelFinalizes(t *testing.T) {
	sb := newTestStatusBar(t)

	sb.StartLoading("canteen")
	time.Sleep(150 * time.Millisecond) // let the animation tick
	sb.DoneLoading()

	// The animation receives the buffered signal on its next
	// pass, at most one tick away.
	deadline := time.Now().Add(2 * time.Second)
	for {
		sb.mutex.Lock()
		label := sb.field.GetLabel()
		sb.mutex.Unlock()

		if label == "Finished Loading" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("label did not settle: %q", label)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
