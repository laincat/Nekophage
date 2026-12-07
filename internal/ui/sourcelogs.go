package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/laincat/nekophage/internal/core"
)

// The source log panel.
//
// A source's own console output — and Core's failures on its behalf, such as a
// value that could not be converted — used to go to stderr and nowhere else. A
// user who starts the app from a launcher therefore had no way to answer "why did
// this source fail": the line naming the real cause was invisible, and the app
// showed only the error the source produced afterwards, which is usually a
// misleading one such as a null dereference.
//
// Core keeps the last lines, so this is only a view over them.

// logPanel is the window's state; the zero value means "not opened yet".
type logPanel struct {
	win  *mygo.Window
	open bool
}

// openSourceLogs shows the panel, or focuses it when it is already up.
func (a *App) OpenSourceLogs() {
	if a.logs.win != nil && a.logs.open {
		a.logs.win.Show()
		a.logs.win.Focus()
		// A fresh read on every open: the point is what happened last.
		a.logs.win.Update(bump)
		return
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:   "源日志",
		Width:   760,
		Height:  480,
		Content: ui.View(rerender(func() { a.logView() })),
	})
	a.logs.win, a.logs.open = win, true
	win.OnClosed(func() { a.logs.open = false })
	win.Show()
	win.Focus()
}

// logView draws the lines and the controls over them.
func (a *App) logView() {
	c := ui.Current()
	t := c.Theme()
	lines := a.core.LogLines()
	ui.Column().Style(s.Gap(8), s.Padding(12)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Button("复制全部").OnClick(func() {
				defer bump()
				mygo.Clipboard.WriteText(sourceLogText(lines))
			})
			ui.Button("清空").OnClick(func() {
				defer bump()
				a.core.ClearLogs()
				a.logs.win.Update(bump)
			})
			ui.Button("刷新").OnClick(func() {
				defer bump()
				a.logs.win.Update(bump)
			})
			ui.Textf("%d 行(最多保留 %d 行)", len(lines), core.MaxLogLines()).
				Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(lines) == 0 {
			ui.Text("还没有源输出日志。源打印的内容,以及 Core 代表源产生的错误,都会出现在这里。").
				Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			return
		}
		// Oldest first, as a terminal shows it: the line before a failure is
		// usually the explanation for it.
		ui.Column().Style(s.Gap(2)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, line := range lines {
				// TODO(mygo 1.0): .TextColor(logColor(t, line.Level)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(formatLogLine(line)).Style(s.FontSize(12), s.TextColor(logColor(t, line.Level)))
			}
		})
	})
}

// logColor keeps errors apart from chatter without hiding either.
func logColor(t *ui.Theme, level string) s.Color {
	switch level {
	case "error":
		return t.Danger
	case "warn", "warning":
		return t.Warning
	}
	return t.Text
}

// formatLogLine is one row: time, source, then what was said.
func formatLogLine(l core.LogLine) string {
	key := l.Key
	if key == "" {
		key = "(app)"
	}
	title := l.Title
	if title == "" {
		title = "JS"
	}
	// A source may log a multi-line value; one line per row keeps the panel
	// readable and the timestamp meaningful.
	content := strings.ReplaceAll(l.Content, "\r\n", " ⏎ ")
	content = strings.ReplaceAll(content, "\n", " ⏎ ")
	return fmt.Sprintf("%s  %-16s %s: %s", l.Time.Format("15:04:05"), key, title, content)
}

// sourceLogText is what 复制全部 puts on the clipboard, in a form that can be
// pasted into a bug report.
func sourceLogText(lines []core.LogLine) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(formatLogLine(l))
		b.WriteString("\n")
	}
	return b.String()
}
