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

// fetchMensa resolves the canteen by name and fetches its upcoming menus.
//
// On error the canteen and the menus fetched so far are returned as well,
// so the caller can still render them. A missing canteen is not an error:
// it yields an empty result without an error.
func fetchMensa(ctx context.Context, name string) (*openmensa.Canteen, []openmensa.Menu, error) {
	canteens, err := client.Canteens.Search(ctx, name)
	if err != nil {
		return nil, nil, err
	}

	if len(canteens) < 1 {
		return nil, nil, nil
	}

	mensa := canteens[0]

	// Fetch the upcoming Speisepläne, one day at a time
	var menus []openmensa.Menu
	for menu, err := range client.Meals.Upcoming(ctx, mensa.ID) {
		if err != nil {
			return &mensa, menus, err
		}
		menus = append(menus, menu)
	}

	return &mensa, menus, nil
}

// This is the function that loads mensa information asynchonously
func mealLoader(app *tview.Application, mensaName <-chan string) {
	for m := range mensaName {
		// Bound each selection so the status bar
		// cannot spin forever on a hung connection.
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		mensa, menus, err := fetchMensa(ctx, m)
		cancel()

		// Forward errors but keep loading:
		// dying here would silently kill all further selections.
		if err != nil {
			errs <- err
		}

		// Keep the stored menus in sync with the calendar,
		// even when loading failed halfway through.
		availMenus = menus

		if mensa != nil {
			today := time.Now().Truncate(24 * time.Hour)
			for _, menu := range menus {
				date := menu.Day.Date.Time
				var desc string
				if today.Equal(date) {
					desc = "Today"
				} else {
					desc = date.Format("Monday, January 2")
				}

				app.QueueUpdate(func() {
					calendar.AddItem(desc, "", 0, nil)
				})
			}

			if len(menus) > 0 {
				cfg.Last.Name = mensa.Name
			}
		}

		// Every selection ends with DoneLoading,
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
