// Package presentation gives the app's windows one palette and one way to fill
// them.
//
// MyGo draws the windows; this package decides what they look like, so the main
// window, the source manager and the rest do not each invent colors. The reader
// and player pages are web pages, and follow the same choice through their own
// settings (see internal/ui/appearance.go).
package presentation

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Background is the dark canvas the app draws on.
const Background = "#192823"

// lightBackground is its counterpart when the app follows a light desktop.
const lightBackground = "#faf9f3"

// Light is the palette of a light window: the same greens, turned over, so the
// app does not look like two different programs depending on the desktop.
func Light() *ui.Theme {
	t := ui.LightTheme()
	t.Background, t.Surface = style.Hex(lightBackground), style.Hex("#edf0e6")
	t.Text, t.TextMuted = style.Hex("#192f26"), style.Hex("#506257")
	t.Border, t.SurfaceHover, t.SurfacePressed = style.Hex("#adb9aa"), style.Hex("#e0e7da"), style.Hex("#c9dcc6")
	t.Accent, t.AccentHover, t.AccentPressed = style.Hex("#275e46"), style.Hex("#204f3a"), style.Hex("#183e2c")
	t.Focus, t.FocusRingWidth, t.Radius = t.Accent, 3, 8
	return t
}

// Dark is the palette of a dark window, and the app's default.
func Dark() *ui.Theme {
	t := ui.DarkTheme()
	t.Background, t.Surface = style.Hex(Background), style.Hex("#253830")
	t.Text, t.TextMuted = style.Hex("#f4f3e7"), style.Hex("#bacbc2")
	t.Border, t.SurfaceHover, t.SurfacePressed = style.Hex("#52695c"), style.Hex("#344c40"), style.Hex("#436350")
	t.Accent, t.AccentHover, t.AccentPressed, t.AccentText = style.Hex("#b7dfb2"), style.Hex("#d2ecc8"), style.Hex("#9cca98"), style.Hex("#15291f")
	t.Focus, t.FocusRingWidth, t.Radius = t.Accent, 3, 8
	return t
}

// View draws a window's content in the app's palette.
//
// The window keeps following the desktop's light or dark appearance, with these
// two palettes in place of MyGo's own; which of them is used is the app's
// appearance choice, applied where the choice is made (mygo.Theme.SetSource).
// The desktop's accent, contrast and text size are followed on top of them.
func View(draw func()) *ui.Content {
	return ui.View(func() {
		c := ui.Current()
		prefs := c.Preferences()
		c.SetThemes(Light().WithPreferences(prefs), Dark().WithPreferences(prefs))
		draw()
	})
}
