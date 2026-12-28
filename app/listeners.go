package app

import (
	"fmt"

	"github.com/rivo/tview"
)

const bullet = '\u2022'

// dateIndex musste be used to store the calendar state:
//
// When mealSelected loads menu data, the previously used
// function calendar.GetCurrentItem() still reported the old index.
var dateIndex int

// If the selected mensa has changed, load its opening dates
func mensaSelected(index int, mainText, secondaryText string, shortcut rune) {
	// Fetch canteen
	calendar.Clear()
	menuList.Clear()
	infoTable.Clear()

	// Store the selection. If the loader is busy with an older
	// canteen, this selection supersedes it: the loader picks up the
	// latest one once it is free, instead of dropping this one.
	mensaSelMux.Lock()
	mensaSel = canteens[index]
	mensaSelSet = true
	mensaSelMux.Unlock()

	// Interrupt the load in flight, if any, so the loader does not
	// wait for a canteen the user has moved on from.
	loadCancelMux.Lock()
	cancel := loadCancel
	loadCancelMux.Unlock()
	if cancel != nil {
		cancel()
	}

	// Wake the loader. If a wake-up is already pending, nothing is
	// lost: the loader re-reads the selection above when it wakes.
	select {
	case mensaKick <- struct{}{}:
	default:
	}
}

// If the selected date has changed, load the meals for that date
func dateSelected(index int, mainText, secondaryText string, shortcut rune) {
	// Update state ASAP
	dateIndex = index

	menuList.Clear()
	for i, m := range availMenus[index].Meals {
		shortcut := rune(0)
		if i < 9 {
			shortcut = rune('1' + i)
		}

		cat := titler.String(m.Category)

		menuList.AddItem(m.Name, cat, shortcut, nil)
	}
}

// If the selected menu has changed, load details for that menu
func mealSelected(index int, mainText, secondaryText string, shortcut rune) {
	infoTable.Clear()

	// Set details for the selected meal
	meal := availMenus[dateIndex].Meals[index]

	var row int

	// Add prices
	for _, k := range priceSort(meal.Prices) {
		group := titler.String(k)
		infoTable.SetCell(row, 0, tview.NewTableCell(group).SetExpansion(1))
		price := fmt.Sprintf("%.2f€", meal.Prices[k])
		infoTable.SetCell(row, 1, tview.NewTableCell(price).SetAlign(tview.AlignRight))
		row = row + 1
	}

	// Add notes
	for _, n := range meal.Notes {
		note := fmt.Sprintf("%c %s", bullet, n)
		cell := tview.NewTableCell(note).SetExpansion(1)
		colorize(cell)
		infoTable.SetCell(row, 0, cell)
		row = row + 1
	}

	infoTable.ScrollToBeginning()
}
