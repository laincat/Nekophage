package ui

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// state.go holds the views every screen shares for the states that are not
// content: loading, empty and failed. They live in one place so the whole window
// says them the same way, in the palette's tones rather than a literal red, and
// so a slow screen keeps its shape instead of jumping when the content arrives.
//
// A screen whose loading shape turns out to be wrong can still show what it had
// before: legacyStatesInUse (NK_STATE_VIEWS=legacy, or the tools) picks the old
// spinner and one-line notice for every screen at once, without a second switch
// per screen.

// stateLoadingSkeleton reports whether a screen should keep its shape while it
// loads instead of showing one line of text.
func (a *App) stateLoadingSkeleton() bool { return !a.legacyStates }

// stateAction is one button a state offers: a retry, or the way into whatever
// fixes the problem.
type stateAction struct {
	Label string
	Do    func()
}

// stateActions draws a state's buttons, the first one as the main action.
func stateActions(actions []stateAction) {
	if len(actions) == 0 {
		return
	}
	ui.Row().Style(style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
		for i, action := range actions {
			action := action
			if i == 0 {
				ui.PrimaryButton(action.Label).OnClick(func() {
					if action.Do != nil {
						action.Do()
					}
				})
				continue
			}
			ui.Button(action.Label).OnClick(func() {
				if action.Do != nil {
					action.Do()
				}
			})
		}
	})
}

// emptyState is what a screen that worked and found nothing says. The detail
// line gives the reason when it is known: a source with no results and a machine
// that is offline are different answers. Extra keeps whatever else the screen
// shows, such as the searches made before.
type emptyState struct {
	Title   string
	Detail  string
	Actions []stateAction
	Extra   func()
}

// stateEmpty draws an empty screen.
func stateEmpty(s emptyState) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center),
		style.Justify(style.Center), style.Padding(24), style.Gap(10)).Children(func() {
		ui.Text(s.Title).Style(style.FontSize(20), style.FontWeight(style.Bold))
		if s.Detail != "" {
			ui.Text(s.Detail).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		}
		stateActions(s.Actions)
		if s.Extra != nil {
			s.Extra()
		}
	})
}

// stateLoadingView keeps the shape of what is coming while a screen loads, or
// shows the compact line where the app was told to keep its old look.
func (a *App) stateLoadingView(skeleton func(), message string) {
	if a.stateLoadingSkeleton() {
		skeleton()
		return
	}
	stateLoading(message)
}

// stateError draws a failure where a screen has nothing else to show. The main
// window keeps its one error line under the header; a screen with room says what
// failed in a panel of its own, centered, and offers the way back, which a line
// alone cannot.
func stateError(message string, actions ...stateAction) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center),
		style.Justify(style.Center), style.Padding(24)).Children(func() {
		ui.Column().Style(style.Gap(10), style.Padding(16, 20), style.MaxWidth(560),
			style.Background(style.Palette.Surface), style.Radius(10)).Children(func() {
			ui.Text("没有成功").Style(style.FontSize(15), style.FontWeight(style.Bold))
			ui.Text(message).Style(style.FontSize(12), style.TextColor(style.Palette.Danger)).Selectable()
			stateActions(actions)
		})
	})
}

// stateErrorLine is one failed line inside a panel that has other things to
// show: no buttons, just the failure in the palette's danger tone.
func stateErrorLine(message string) {
	if message == "" {
		return
	}
	ui.Text(message).Style(style.FontSize(12), style.TextColor(style.Palette.Danger)).Selectable()
}

// stateLoading is the compact line a panel shows while it works.
func stateLoading(message string) {
	ui.Row().Style(style.Padding(8, 16), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Spinner()
		ui.Text(message).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	})
}

// stateBlock is one placeholder block: the size of what is coming, in the
// palette's surface tones, so a slow screen keeps its shape.
func stateBlock(width, height float32) {
	ui.Box().Style(style.Width(width), style.Height(height), style.Radius(6),
		style.Background(style.Palette.SurfacePressed))
}

// stateSkeletonGrid draws the shape of a result grid: a few rows of cover,
// title and subtitle, at the size the cards take, so the field and the pager do
// not move when the results arrive.
func stateSkeletonGrid() {
	const columns = 4
	ui.Column().Style(style.Grow(1), style.Padding(16), style.Gap(16)).Children(func() {
		for row := 0; row < 2; row++ {
			ui.Row().Style(style.Gap(16), style.Align(style.Start)).Children(func() {
				for column := 0; column < columns; column++ {
					ui.Column().Style(style.Width(150), style.Gap(8)).Children(func() {
						stateBlock(150, 210)
						stateBlock(118, 12)
						stateBlock(84, 10)
					})
				}
			})
		}
	})
}

// stateSkeletonRows draws the shape of a list: a small cover, a title, a line of
// secondary text.
func stateSkeletonRows(rows int) {
	ui.Column().Style(style.Grow(1), style.Padding(12, 16), style.Gap(8)).Children(func() {
		for i := 0; i < rows; i++ {
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				stateBlock(64, 86)
				ui.Column().Style(style.Gap(6)).Children(func() {
					stateBlock(260, 14)
					stateBlock(180, 11)
				})
			})
		}
	})
}

// stateSkeletonPanel draws the header and body space of a detail screen, so a
// slow source keeps the shape of the page it is about to fill.
func stateSkeletonPanel() {
	ui.Row().Style(style.Grow(1), style.Align(style.Start)).Children(func() {
		ui.Column().Style(style.Width(224), style.Padding(16), style.Gap(10)).Children(func() {
			stateBlock(192, 250)
			stateBlock(120, 12)
			stateBlock(90, 12)
		})
		ui.Column().Style(style.Grow(1), style.Padding(16), style.Gap(10)).Children(func() {
			stateBlock(320, 23)
			stateBlock(460, 13)
			stateBlock(400, 13)
			for i := 0; i < 6; i++ {
				stateBlock(380, 18)
			}
		})
	})
}

// stateArtwork is the tile a result without a cover shows: a placeholder in the
// palette's tones with the title's first character, so the grid never waits on
// an image the source never named.
func stateArtwork(title string, width, height float32) {
	ui.Box().Style(style.Width(width), style.Height(height), style.Radius(6),
		style.Background(style.Palette.SurfacePressed), style.Align(style.Center),
		style.Justify(style.Center), style.Overflow(style.Clip)).Children(func() {
		ui.Column().Style(style.Gap(2), style.Align(style.Center)).Children(func() {
			initial := "无"
			for _, r := range title {
				initial = string(r)
				break
			}
			ui.Text(initial).Style(style.FontSize(height/4), style.FontWeight(style.Bold),
				style.TextColor(style.Palette.TextMuted))
			ui.Text("暂无封面").Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
		})
	})
}
