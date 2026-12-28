package app

import (
	"context"
	"sync"

	"github.com/j0hax/go-openmensa/v2"
	"github.com/j0hax/mz/app/statusbar"
	"github.com/j0hax/mz/config"
	"github.com/rivo/tview"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// errs serves as a delegation for errors
var errs = make(chan error, 1)

// mensaKick wakes the meal loader for a new canteen selection. It is
// buffered, so signaling never blocks; at most one wake-up is pending.
var mensaKick = make(chan struct{}, 1)

// The latest canteen selection. mensaSelected (application goroutine)
// stores it; mealLoader consumes it. While a load is running, a newer
// selection supersedes the pending one instead of being dropped.
var (
	mensaSelMux sync.Mutex
	mensaSel    openmensa.Canteen
	mensaSelSet bool
)

// loadCancel cancels the canteen load currently in flight, if any.
// mealLoader registers it while fetching; mensaSelected calls it, so a
// superseded fetch does not run to completion.
var (
	loadCancelMux sync.Mutex
	loadCancel    context.CancelFunc
)

// canteens holds every loaded canteen, indexed like the items of
// mensaList. It is only touched on the application's goroutine.
var canteens []openmensa.Canteen

// client is shared by all OpenMensa requests;
// it is safe for concurrent use.
var client *openmensa.Client

// availMenus stores the currently available dates and meals of a canteen
var availMenus []openmensa.Menu

// Generic title case
var titler = cases.Title(language.Und)

// mensaList allows canteens to be selected
var mensaList = tview.NewList()

// calendar allows dates to be selected
var calendar = tview.NewList()

// menuList displays all meals served by a canteen on a given day
var menuList = tview.NewList()

// infoTable shows prices of a selected meal
var infoTable = tview.NewTable()

// statusBar displays a small bar at the bottom of the application
var statusBar *statusbar.StatusBar

var cfg *config.Configuration

func StartApp(config *config.Configuration, version string) {
	cfg = config

	// Identify this app and its version to the API
	client = openmensa.NewClient(openmensa.WithUserAgent("mz/" + version + " (github.com/j0hax/mz)"))

	app := tview.NewApplication()

	statusBar = statusbar.NewStatusBar(app)

	app.EnableMouse(true)

	pages := tview.NewPages()

	setupLayout(app, pages)

	// Display error modal if needed
	go errWatcher(app, pages, errs)

	go mealLoader(app, mensaKick)

	// Load list of canteens
	go loadCanteens(app, mensaList, cfg.Last.Name)

	mensaList.SetSelectedFunc(mensaSelected)
	calendar.SetChangedFunc(dateSelected)
	menuList.SetChangedFunc(mealSelected)

	if err := app.SetRoot(pages, true).Run(); err != nil {
		panic(err)
	}
}
