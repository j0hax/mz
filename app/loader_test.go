package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/j0hax/go-openmensa/v2"
	"github.com/j0hax/mz/app/statusbar"
	"github.com/j0hax/mz/config"
	"github.com/rivo/tview"
)

// setupLoaderTest starts a tview application with an in-memory screen and
// points the package-level state at a fresh meal loader backed by the
// given API handler. Selections must be made through selectCanteen, so
// they run on the application's goroutine like in the real program.
func setupLoaderTest(t *testing.T, handler http.HandlerFunc) *tview.Application {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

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

	client = openmensa.NewClient(
		openmensa.WithEndpoint(srv.URL),
		openmensa.WithUserAgent("mz-test"),
	)
	cfg = &config.Configuration{}
	statusBar = statusbar.NewStatusBar(app)

	// A fresh kick channel isolates this test's loader: goroutines
	// left over from earlier tests stay parked on their old channel.
	mensaKick = make(chan struct{}, 1)

	mensaSelMux.Lock()
	mensaSel = openmensa.Canteen{}
	mensaSelSet = false
	mensaSelMux.Unlock()

	loadCancelMux.Lock()
	loadCancel = nil
	loadCancelMux.Unlock()

	go mealLoader(app, mensaKick)

	return app
}

// selectCanteen makes mensaSelected run on the application's goroutine.
func selectCanteen(app *tview.Application, index int) {
	app.QueueUpdate(func() {
		mensaSelected(index, "", "", 0)
	})
}

// onApp reads a value on the application's goroutine, where the
// shared state lives, and returns it to the caller.
func onApp[T any](app *tview.Application, read func() T) T {
	var v T
	app.QueueUpdate(func() {
		v = read()
	})
	return v
}

// eventually waits until cond holds, and fails the test if it never does.
func eventually(t *testing.T, cond func() bool, msg string) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal(msg)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// writeJSON answers with a JSON body; the client verifies the content type.
func writeJSON(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Write(body)
}

// dayJSON and mealJSON describe one open day and one meal served on it.
func dayJSON(date string) []byte {
	b, _ := json.Marshal([]map[string]any{{"date": date, "closed": false}})
	return b
}

func mealJSON() []byte {
	b, _ := json.Marshal([]map[string]any{{
		"id":       1,
		"name":     "Schnitzel",
		"category": "Hauptgericht",
		"prices":   map[string]float64{"students": 3.5},
	}})
	return b
}

// TestMealLoaderSupersedesSelection covers rapid selections: while the
// first canteen is still loading, a second one is selected. The second
// must interrupt the first fetch and be the one that gets published;
// the superseded load must not leak its error to the user.
func TestMealLoaderSupersedesSelection(t *testing.T) {
	today := time.Now().Format(openmensa.DateLayout)

	// entered signals that canteen 1's days request is in flight;
	// the handler then hangs until the request is canceled.
	entered := make(chan struct{}, 1)

	app := setupLoaderTest(t, func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case strings.HasSuffix(path, "/days") && strings.Contains(path, "/canteens/1/"):
			entered <- struct{}{}
			<-r.Context().Done()
		case strings.HasSuffix(path, "/days") && strings.Contains(path, "/canteens/2/"):
			writeJSON(w, dayJSON(today))
		case strings.HasSuffix(path, "/meals") && strings.Contains(path, "/canteens/2/"):
			writeJSON(w, mealJSON())
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	canteens = []openmensa.Canteen{
		{ID: 1, Name: "Alte Mensa"},
		{ID: 2, Name: "Neue Mensa"},
	}

	selectCanteen(app, 0)

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first load did not start")
	}

	// Select a different canteen while the first load is running.
	selectCanteen(app, 1)

	eventually(t, func() bool {
		return onApp(app, func() int { return calendar.GetItemCount() }) > 0
	}, "the latest selection was not loaded")

	menus := onApp(app, func() []openmensa.Menu { return availMenus })
	if len(menus) != 1 || menus[0].Meals[0].Name != "Schnitzel" {
		t.Fatalf("unexpected menus published: %+v", menus)
	}

	if name := onApp(app, func() string { return cfg.Last.Name }); name != "Neue Mensa" {
		t.Fatalf("cfg.Last.Name = %q, want %q", name, "Neue Mensa")
	}

	// The canceled fetch was superseded on purpose: the load must
	// end with the latest canteen's message, not an error.
	eventually(t, func() bool {
		label, text := statusBar.State()
		return label == "Finished Loading" && text == "Neue Mensa"
	}, "the status bar did not settle on the latest selection")
}

// TestMealLoaderReportsErrorAndSurvives covers a failing load: the error
// must be reported, and the loader must keep serving later selections
// instead of dying silently.
func TestMealLoaderReportsErrorAndSurvives(t *testing.T) {
	today := time.Now().Format(openmensa.DateLayout)

	app := setupLoaderTest(t, func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case strings.HasSuffix(path, "/days") && strings.Contains(path, "/canteens/1/"):
			w.WriteHeader(http.StatusInternalServerError)
		case strings.HasSuffix(path, "/days") && strings.Contains(path, "/canteens/2/"):
			writeJSON(w, dayJSON(today))
		case strings.HasSuffix(path, "/meals") && strings.Contains(path, "/canteens/2/"):
			writeJSON(w, mealJSON())
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	canteens = []openmensa.Canteen{
		{ID: 1, Name: "Kaputte Mensa"},
		{ID: 2, Name: "Gute Mensa"},
	}

	selectCanteen(app, 0)

	// The failing load reports its error in the status bar...
	eventually(t, func() bool {
		label, text := statusBar.State()
		return label == "Error" && strings.Contains(text, "Kaputte Mensa")
	}, "the load error was not shown")

	// ...and the loader keeps working for later selections.
	selectCanteen(app, 1)

	eventually(t, func() bool {
		return onApp(app, func() int { return calendar.GetItemCount() }) > 0
	}, "the loader did not survive the error")

	if name := onApp(app, func() string { return cfg.Last.Name }); name != "Gute Mensa" {
		t.Fatalf("cfg.Last.Name = %q, want %q", name, "Gute Mensa")
	}

	eventually(t, func() bool {
		label, text := statusBar.State()
		return label == "Finished Loading" && text == "Gute Mensa"
	}, "the status bar did not settle after the successful load")
}
