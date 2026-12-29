// Package tuitest provides helpers for exercising tview applications
// in tests against an in-memory screen.
package tuitest

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// NewApp returns a tview application rendering into a simulation
// screen, already running in the background. It is stopped when the
// test ends.
func NewApp(t *testing.T) *tview.Application {
	t.Helper()

	screen := tcell.NewSimulationScreen("")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}

	app := tview.NewApplication()
	app.SetScreen(screen)

	// app.Run exits when the test's cleanup calls Stop below; any
	// result it returns at that point is moot, so discard it.
	go func() {
		_ = app.Run()
	}()
	t.Cleanup(app.Stop)

	return app
}
