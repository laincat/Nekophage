package ui

import (
	"slices"

	"github.com/egoist/mygo"

	"github.com/laincat/nekophage/internal/profile"
	"github.com/laincat/nekophage/internal/store"
)

// The window's appearance is one choice with two readers: the windows, which
// MyGo draws, and the reader and player pages, which follow the settings store.
// Choosing it in one place keeps the two from disagreeing.

// appearanceSources is the set of choices, in the order the control cycles them.
var appearanceSources = []mygo.ThemeSource{mygo.ThemeDark, mygo.ThemeLight, mygo.ThemeSystem}

// appearanceSource turns what was saved into a choice. A missing or unknown
// value is the app's default: dark.
func appearanceSource(saved string) mygo.ThemeSource {
	source := mygo.ThemeSource(saved)
	if slices.Contains(appearanceSources, source) {
		return source
	}
	return mygo.ThemeDark
}

// appearanceLabel names a choice for the control that shows it.
func appearanceLabel(source mygo.ThemeSource) string {
	switch source {
	case mygo.ThemeLight:
		return "外观：浅色"
	case mygo.ThemeSystem:
		return "外观：跟随系统"
	default:
		return "外观：深色"
	}
}

// nextAppearance is what one press of that control chooses.
func nextAppearance(current mygo.ThemeSource) mygo.ThemeSource {
	i := slices.Index(appearanceSources, current)
	if i < 0 {
		return appearanceSources[0]
	}
	return appearanceSources[(i+1)%len(appearanceSources)]
}

// changeAppearance saves the choice, applies it to the windows and hands the
// same choice to the reader and player pages, so a page opened later is drawn
// the way the window is. The write is off the window's thread; the theme is set
// from the window's own update, because only a real window can change it.
func (a *App) changeAppearance(source mygo.ThemeSource) {
	a.mu.Lock()
	a.appearance = source
	a.mu.Unlock()
	a.appearanceWrites.Go(func() {
		err := a.saveAppearanceTo(a.settingsPath(), source)
		if err == nil {
			err = a.writeReaderTheme(source)
		}
		if a.win == nil {
			// A tool without a window keeps the state; there is no frame
			// thread to set the appearance on.
			return
		}
		a.win.Update(func() {
			a.mu.Lock()
			if err != nil {
				a.notice = "保存外观失败：" + explain(err)
			}
			a.mu.Unlock()
			mygo.Theme.SetSource(source)
			bump()
		})
	})
}

// saveAppearanceTo writes the choice, keeping what else the window remembered.
func (a *App) saveAppearanceTo(path string, source mygo.ThemeSource) error {
	prefs, _ := profile.ReadPreferences(path)
	prefs.Theme = string(source)
	return profile.WritePreferences(path, prefs)
}

// writeReaderTheme makes the embedded pages follow the window's appearance: the
// reader asks for Reader.theme through its own settings, so the choice is
// written where the reader looks instead of the two being set separately.
func (a *App) writeReaderTheme(source mygo.ThemeSource) error {
	st, err := store.OpenSettings(a.core.DataDir())
	if err != nil {
		return err
	}
	base, err := st.ReadBase()
	if err != nil {
		return err
	}
	if base.Reader.Theme == string(source) {
		return nil
	}
	base.Reader.Theme = string(source)
	return st.WriteBase(base)
}

// AppearanceForCheck is the appearance in use, so a tool can name what it is
// about to change.
func (a *App) AppearanceForCheck() mygo.ThemeSource {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.appearance
}

// SetAppearanceForCheck chooses an appearance as the control does, so a tool
// measures the same path a press takes rather than a second one beside it.
func (a *App) SetAppearanceForCheck(source string) {
	a.changeAppearance(appearanceSource(source))
}
