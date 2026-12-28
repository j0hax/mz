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
	// epoch identifies the current status bar state. It advances on
	// every state change (a new load, an error). The animation
	// goroutine stamps its updates with the epoch it started in, and
	// stale updates are discarded when applied, so a finishing or
	// superseded animation can never overwrite a newer state.
	epoch uint64

	// mutex guards loading/loadingDone/epoch and the field. Field
	// changes run on the application's goroutine inside queued
	// updates and take the mutex there, so readers on other
	// goroutines (tests) see a consistent state.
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

// State returns the label and the text currently shown in the bar.
func (f *StatusBar) State() (label, text string) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.field.GetLabel(), f.field.GetText()
}

// setState applies label and text in a single update, but only while
// epoch is still the current state.
func (f *StatusBar) setState(epoch uint64, label, text string) {
	f.app.QueueUpdateDraw(func() {
		f.mutex.Lock()
		defer f.mutex.Unlock()
		if f.epoch != epoch {
			// A newer state has taken over; discard this update.
			return
		}
		f.field.SetLabelWidth(len(label) + 1)
		f.field.SetLabel(label)
		f.field.SetText(text)
	})
}

// setMessage updates the text, but only while epoch is still the
// current state.
func (f *StatusBar) setMessage(epoch uint64, message string) {
	f.app.QueueUpdateDraw(func() {
		f.mutex.Lock()
		defer f.mutex.Unlock()
		if f.epoch != epoch {
			return
		}
		f.field.SetText(message)
	})
}

// StartLoading displays a loading animation with a specified message.
//
// The animation stops as soon as DoneLoading is called.
// Starting a new load while one is running stops the previous animation.
func (f *StatusBar) StartLoading(message string) {
	f.mutex.Lock()
	f.epoch++
	epoch := f.epoch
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

	f.setState(epoch, "Loading", message)

	go f.animate(message, done, epoch)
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

// ShowError displays an error message, replacing any running or
// finished load. The message stays until the next state change.
//
// Like the other methods it is safe to call from any goroutine.
func (f *StatusBar) ShowError(message string) {
	f.mutex.Lock()
	f.epoch++
	epoch := f.epoch
	wasLoading := f.loading
	previous := f.loadingDone
	f.loading = false
	f.mutex.Unlock()

	if wasLoading {
		// The channel is buffered, so this never blocks. It stops
		// the running animation, whose updates are stamped with
		// the old epoch and discarded.
		previous <- true
	}

	f.setState(epoch, "Error", message)
}

// animate shows a loading animation for the given message
// until done is signaled. Its updates are stamped with the epoch the
// animation started in and discarded once the state has moved on.
func (f *StatusBar) animate(message string, done chan bool, epoch uint64) {
	count := 0
	ticker := time.NewTicker(100 * time.Millisecond)
	for {
		select {
		case <-done:
			ticker.Stop()
			if f.currentEpoch() == epoch {
				f.setState(epoch, "Finished Loading", message)
			}
			return
		case <-ticker.C:
			if f.currentEpoch() != epoch {
				ticker.Stop()
				return
			}
			lbl := fmt.Sprintf("%s%s", message, strings.Repeat(".", count%4))
			f.setMessage(epoch, lbl)
			count += 1
		}
	}
}

// currentEpoch returns the epoch of the status bar's current state.
func (f *StatusBar) currentEpoch() uint64 {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.epoch
}
