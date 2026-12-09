package ui

import (
	"github.com/egoist/mygo/ui"

	"github.com/laincat/nekophage/internal/core"
)

// The views of this app read the App's plain fields, as they did before MyGo
// 1.0, when a view ran on every update. A 1.0 view runs once, so each window's
// body is put inside ui.DynamicOn over redraw: Window.Update runs the handler
// that changed the fields and calls bump, and the window builds its body again,
// as the old engine did. Work that leaves the machine reaches the fields the
// same way, through Window.Update.
var redraw = ui.NewSignal(0)

// bump makes every window's body run again at the next frame. Call it in the
// function Window.Update runs, on the main thread.
func bump() {
	redraw.Update(func(v int) int { return v + 1 })
}

// rerender turns a view body into a 1.0 view that runs it again whenever bump
// runs.
func rerender(body func()) func() {
	return func() {
		ui.DynamicOn(func() int { return redraw.Get() }, func(int) { body() })
	}
}

// Widgets that edit a value take a signal in 1.0, not a pointer to a field.
// These keep one signal per widget for as long as the app runs, made on the
// main thread the first time the widget is built, so a rebuild of the body does
// not lose what the user typed or chose.
var (
	strSignals  = map[string]*ui.Signal[string]{}
	intSignals  = map[string]*ui.Signal[int]{}
	boolSignals = map[string]*ui.Signal[bool]{}
)

func strSignal(key string, initial func() string) *ui.Signal[string] {
	if s, ok := strSignals[key]; ok {
		return s
	}
	s := ui.NewSignal(initial())
	strSignals[key] = s
	return s
}

func intSignal(key string, initial func() int) *ui.Signal[int] {
	if s, ok := intSignals[key]; ok {
		return s
	}
	s := ui.NewSignal(initial())
	intSignals[key] = s
	return s
}

func boolSignal(key string, initial func() bool) *ui.Signal[bool] {
	if s, ok := boolSignals[key]; ok {
		return s
	}
	s := ui.NewSignal(initial())
	boolSignals[key] = s
	return s
}

// setBoolSignal gives a widget value that lives as long as the app, or makes it
// the first time. A reload that seeds a list's ticks has to write through the
// same key the widget reads, or the old ticks would stay on the new rows.
func setBoolSignal(key string, v bool) {
	if s, ok := boolSignals[key]; ok {
		s.Set(v)
		return
	}
	boolSignals[key] = ui.NewSignal(v)
}

// resultItem is one card of the results grid: the comic and the source it
// came from, since ids are unique only within a source.
type resultItem struct {
	Comic  core.Comic
	Source string
}

// modeSignal is the segmented control's value, kept in step with a.mode.
func (a *App) modeSignal() *ui.Signal[int] {
	return intSignal("mode", func() int { return a.mode })
}

// querySignal is the search field's text, kept in step with a.query.
func (a *App) querySignal() *ui.Signal[string] {
	return strSignal("query", func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.query
	})
}

// chapterQuerySignal is the chapter filter's text.
func (a *App) chapterQuerySignal() *ui.Signal[string] {
	return strSignal("chapter-query", func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.chapterQuery
	})
}

// keepSignal points a widget's signal at the value the app's state shows, when
// the body runs again: a Watch's apply is where 1.0 allows a write, unlike a
// view's body.
func keepSignal[T comparable](sig *ui.Signal[T], want func() T) {
	ui.Watch(func() T {
		redraw.Get()
		return want()
	}, func(v, _ T) {
		if sig.Peek() != v {
			sig.Set(v)
		}
	})
}
