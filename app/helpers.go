package app

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/j0hax/go-openmensa/v2"
	"github.com/rivo/tview"
)

// loadCanteens retrieves canteens and populates the passed list with them.
// Canteens are streamed page by page, so the list fills up while loading.
//
// Currently, name and adress are loaded without further configuration.
func loadCanteens(app *tview.Application, list *tview.List, selected string) {
	statusBar.StartLoading("all canteens")

	// Bound the whole listing so it cannot hang forever
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Position of the last viewed canteen within the list
	var index int
	var found bool

	// Keep the behavior of the former FindItems lookup:
	// an ignore-case substring match on the canteen name.
	sel := strings.ToLower(selected)

	added := 0
	listed := true
	for canteen, err := range client.Canteens.Iterate(ctx) {
		if err != nil {
			errs <- err
			listed = false
			break
		}

		if !found && sel != "" && strings.Contains(strings.ToLower(canteen.Name), sel) {
			index = added
			found = true
		}

		app.QueueUpdate(func() {
			list.AddItem(canteen.Name, canteen.Address, 0, nil)
			canteens = append(canteens, canteen)
		})
		added++
	}

	// The listing is done. Stop its animation before restoring
	// the selection, which starts its own load.
	statusBar.DoneLoading()

	// Only restore the selection from a complete listing.
	// A partial one would select an arbitrary canteen and
	// overwrite the saved state in cfg.
	if listed {
		app.QueueUpdate(func() {
			mensaList.SetCurrentItem(index)
		})
		app.QueueEvent(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
	}
}

// priceSort returns the keys in the ascending order
// of their mapped values. The keys for zero values are not included.
func priceSort(prices map[string]float64) []string {
	// Copy map keys
	keys := make([]string, 0, len(prices))
	for key := range prices {
		if prices[key] > 0 {
			keys = append(keys, key)
		}
	}

	// Sort map keys by value
	sort.Slice(keys, func(i, j int) bool {
		return prices[keys[i]] < prices[keys[j]]
	})

	return keys
}

// colorize sets the color of a table cell depending on the text it contains.
// For example, a vegan meal may be colored green.
func colorize(cell *tview.TableCell) {
	text := strings.ToLower(cell.Text)

	if strings.Contains(text, "veg") {
		cell.SetTextColor(tcell.ColorGreen)
	}

	// Todo: find more nice things to colorize
}

// fetchMeals fetches the upcoming menus of a canteen, one day at a time.
//
// On error the menus fetched so far are returned as well,
// so the caller can still render them.
func fetchMeals(ctx context.Context, canteen openmensa.Canteen) ([]openmensa.Menu, error) {
	var menus []openmensa.Menu

	for menu, err := range client.Meals.Upcoming(ctx, canteen.ID) {
		if err != nil {
			return menus, err
		}
		menus = append(menus, menu)
	}

	return menus, nil
}

// mealLoader loads the menus of the selected canteen. Every new
// selection sends a kick; while a load is running, a newer selection
// supersedes it: the loader cancels the fetch in flight and picks up
// the latest canteen, so rapid selections coalesce instead of piling up.
func mealLoader(app *tview.Application, kick <-chan struct{}) {
	for range kick {
		mensaSelMux.Lock()
		canteen, pending := mensaSel, mensaSelSet
		mensaSelSet = false
		mensaSelMux.Unlock()

		if !pending {
			// Stale kick: the selection was superseded or already handled.
			continue
		}

		// Bound the selection so the status bar
		// cannot spin forever on a hung connection.
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)

		// Register the cancel before starting the animation, so a
		// selection made while the status bar updates can still
		// interrupt this load: a newer selection cancels it instead
		// of waiting for it to finish.
		loadCancelMux.Lock()
		loadCancel = cancel
		loadCancelMux.Unlock()

		statusBar.StartLoading(canteen.Name)

		menus, err := fetchMeals(ctx, canteen)
		cancel()

		loadCancelMux.Lock()
		loadCancel = nil
		loadCancelMux.Unlock()

		// A newer selection arrived during the fetch: discard the
		// result and its error; the next kick loads the newer canteen.
		mensaSelMux.Lock()
		superseded := mensaSelSet
		mensaSelMux.Unlock()
		if superseded {
			continue
		}

		// Forward errors but keep loading:
		// dying here would silently kill all further selections.
		if err != nil {
			errs <- err
		}

		// Publish on the application's goroutine: the shared state
		// must only be touched there.
		app.QueueUpdate(func() {
			// Keep the stored menus in sync with the calendar,
			// even when loading failed halfway through.
			availMenus = menus

			today := time.Now().Truncate(24 * time.Hour)
			for _, menu := range menus {
				date := menu.Day.Date.Time
				var desc string
				if today.Equal(date) {
					desc = "Today"
				} else {
					desc = date.Format("Monday, January 2")
				}

				calendar.AddItem(desc, "", 0, nil)
			}

			if len(menus) > 0 {
				cfg.Last.Name = canteen.Name
			}
		})

		// Every published selection ends with DoneLoading,
		// whatever the outcome of the load.
		statusBar.DoneLoading()
	}
}

// errWatcher waits for an error on ec.
// These errors can be dismissed "ignored," so they should not be used in situations
// where the program can not continue.
func errWatcher(app *tview.Application, pages *tview.Pages, ec <-chan error) {
	// Create an error modal
	modal := tview.NewModal()
	modal.SetBackgroundColor(tcell.ColorDarkRed)
	modal.AddButtons([]string{"Dismiss", "Quit"})
	modal.SetDoneFunc(func(buttonIndex int, buttonLabel string) {
		if buttonLabel == "Dismiss" {
			pages.HidePage("error")
		} else if buttonLabel == "Quit" {
			app.Stop()
		}
	})

	// Add the error modal to our pages, but don't show it
	app.QueueUpdateDraw(func() {
		pages.AddPage("error", modal, false, false)
	})

	// Wait for errors
	for e := range ec {
		message := fmt.Sprintf("Error:\n%s", e)
		app.QueueUpdateDraw(func() {
			modal.SetText(message)
			pages.ShowPage("error")
			app.SetFocus(modal)
		})
	}
}
