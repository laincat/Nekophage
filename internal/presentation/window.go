package presentation

import (
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// captionHeight is the band a window with its own title bar keeps for it, in
// DIPs. The window's controls sit inside it, so it does not change with them.
const captionHeight = 38

// captionText is the size of the text in that band. It is 12 rather than 13 or
// 14 on purpose: MyGo draws text at the desktop's scale, and 12 lands on whole
// pixels at 100%, 125% and 150% (12, 15, 18), where 14 would sit on a half one
// at 150% and look soft.
const captionText = 12

// NewWindow wraps a native view in the app's window. Everything about the frame
// that the app draws itself lives here, so the windows do not each decide.
func NewWindow(title string, width, height int, draw func()) *mygo.Window {
	return newWindow(title, width, height, false, nil, draw)
}

// NewWindowHidden is NewWindow for a window that is made before it is shown, as
// the reader is while it waits for the first chapter.
func NewWindowHidden(title string, width, height int, draw func()) *mygo.Window {
	return newWindow(title, width, height, true, nil, draw)
}

// NewWindowWithCaption places caption content beside the window controls. A nil
// caption shows the title.
//
// On Windows the frame is the app's: the caption band is drawn above the
// content and the whole band drags the window, with the space the system keeps
// for its buttons left free. Elsewhere the desktop's own title bar is used,
// which already matches that desktop.
func NewWindowWithCaption(title string, width, height int, caption func(), draw func()) *mygo.Window {
	return newWindow(title, width, height, false, caption, draw)
}

func newWindow(title string, width, height int, hidden bool, caption func(), draw func()) *mygo.Window {
	opts := mygo.WindowOptions{
		Title:           title,
		Width:           width,
		Height:          height,
		Hidden:          hidden,
		BackgroundColor: "light-dark(" + lightBackground + ", " + Background + ")",
	}
	if runtime.GOOS != "windows" {
		opts.Content = View(draw)
		return mygo.NewWindow(opts)
	}
	opts.TitleBarStyle = mygo.TitleBarHidden
	opts.TitleBarHeight = captionHeight
	opts.Content = View(func() {
		// TitleBar is the room the system's buttons take, and it arrives after
		// the window is made: the band is rebuilt when it changes, once with
		// none and once with the real insets.
		bar := ui.Current().TitleBar()
		ui.DynamicOn(func() ui.TitleBar { return bar.Get() }, func(b ui.TitleBar) {
			if b.Height == 0 {
				// Full screen hides the controls; the band goes with them.
				draw()
				return
			}
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ui.Row().
					Style(style.Height(captionHeight), style.Width(style.Fill),
						style.Align(style.Center), style.Gap(6),
						style.Padding(0, b.Right+12, 0, b.Left+16),
						style.Background(style.Palette.Surface)).
					DragWindow().Children(func() {
					if caption != nil {
						caption()
						return
					}
					ui.Text(title).Style(style.FontSize(captionText), style.FontWeight(style.Medium))
				})
				ui.Column().
					Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip)).
					Children(draw)
			})
		})
	})
	return mygo.NewWindow(opts)
}
