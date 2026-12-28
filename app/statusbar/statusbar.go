package statusbar

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/rivo/tview"
)

type StatusBar struct {
	app   *tview.Application
	field *tview.InputField

	// loadingDone signals the animation goroutine of the current
	// load to stop. There is one buffered channel per load:
	// a signal can never be lost to the animation's render
	// window, and never stops another load's goroutine.
	loadingDone chan bool
	// loading reports whether a load is currently running.
	loading bool

	// mutex guards loading/loadingDone and the field. Field changes
	// run on the application's goroutine inside queued updates and
	// take the mutex there, so readers on other goroutines (tests)
	// see a consistent state.
	mutex sync.Mutex
}

func NewStatusBar(application *tview.Application) *StatusBar {
	i := tview.NewInputField()
	i.SetDisabled(true)
	return &StatusBar{
		app:   application,
		field: i,
	}
}

// setLabel updates the label on the application's goroutine, so the
// field is never touched while the screen renders it.
func (f *StatusBar) setLabel(s string) {
	f.app.QueueUpdateDraw(func() {
		f.mutex.Lock()
		defer f.mutex.Unlock()
		f.field.SetLabelWidth(len(s) + 1)
		f.field.SetLabel(s)
	})
}

func (f *StatusBar) setMessage(items ...string) {
	message := strings.Join(items, " ")

	f.app.QueueUpdateDraw(func() {
		f.mutex.Lock()
		defer f.mutex.Unlock()
		f.field.SetText(message)
	})
}

// StartLoading displays a loading animation with a specified message.
//
// The animation stops as soon as DoneLoading is called.
// Starting a new load while one is running stops the previous animation.
func (f *StatusBar) StartLoading(message string) {
	f.setLabel("Loading")

	f.mutex.Lock()
	wasLoading := f.loading
	previous := f.loadingDone
	done := make(chan bool, 1)
	f.loading = true
	f.loadingDone = done
	f.mutex.Unlock()

	if wasLoading {
		// The channel is buffered, so this never blocks
		// and stops the animation of the previous load.
		previous <- true
	}

	go f.animate(message, done)
}

// DoneLoading is called after calling StartLoading to indicate that
// the loading process has finished.
//
// Calling it without a running load is a no-op.
func (f *StatusBar) DoneLoading() {
	f.mutex.Lock()
	if !f.loading {
		f.mutex.Unlock()
		return
	}
	f.loading = false
	done := f.loadingDone
	f.mutex.Unlock()

	// The channel is buffered, so the signal is delivered
	// even while the animation is mid-render.
	done <- true
}

// animate shows a loading animation for the given message
// until done is signaled.
func (f *StatusBar) animate(message string, done chan bool) {
	count := 0
	ticker := time.NewTicker(100 * time.Millisecond)
	for {
		select {
		case <-done:
			ticker.Stop()
			f.setLabel("Finished Loading")
			f.setMessage(message)
			return
		case <-ticker.C:
			lbl := fmt.Sprintf("%s%s", message, strings.Repeat(".", count%4))
			f.setMessage(lbl)
			count += 1
		}
	}
}
