package ui

import (
	"context"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/laincat/nekophage/internal/archive"
)

// Exporting a .venera backup.
//
// Core could read this format and never write one, so a user could move into this
// app and not out of it. What travels is the sources and the search history; the
// shelf and the per-source settings do not, because this client keeps them in its
// own shape rather than the official app's.
//
// Cookies never travel: they are per-source credentials, and an export is a file
// people mail to themselves.

// exportBackup writes a backup to the path the user picks.
func (a *App) exportBackup() {
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      a.dialogParent(),
		Title:       "导出 .venera 备份",
		DefaultPath: "nekophage.venera",
		ButtonLabel: "导出",
		Filters:     []mygo.FileFilter{{Name: "Venera 备份", Extensions: []string{"venera"}}},
	})
	if err != nil {
		a.manage.backupErr = explain(err)
		a.manageWin.Update(bump)
		return
	}
	if path == "" {
		// The user closed the dialog; nothing to report.
		return
	}
	a.manage.backupBusy = true
	a.manage.backupErr, a.manage.backupNotice = "", ""
	a.manageWin.Update(bump)
	go func() {
		ctx, cancel := a.manageContext()
		defer cancel()
		err := archive.Export(ctx, path, a.core, a.searches)
		a.manageWin.Update(func() {
			defer bump()
			m := &a.manage
			m.backupBusy = false
			if err != nil {
				m.backupErr = explain(err)
				return
			}
			m.backupNotice = "已导出到 " + path
		})
	}()
}

func (a *App) writeBackup(path string) error {
	return archive.Export(context.Background(), path, a.core, a.searches)
}

// exportRow draws the export control beside the import one, and the way into the
// log panel: an export or an import that fails is exactly when the source's own
// lines explain why.
func (a *App) exportRow(t *ui.Theme) {
	m := &a.manage
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Button("源日志").OnClick(func() {
			defer bump()
			a.OpenSourceLogs()
		})
		ui.Button("导出 .venera 备份").Disabled(m.backupBusy).OnClick(func() {
			defer bump()
			a.exportBackup()
		})
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("导出源、源数据与搜索历史;不含 Cookie").Style(s.FontSize(11), s.TextColor(t.TextMuted))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if m.backupBusy {
			ui.Spinner()
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("正在写入…").Style(s.FontSize(12), s.TextColor(t.TextMuted))
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if m.backupNotice != "" {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(m.backupNotice).Style(s.FontSize(11), s.TextColor(t.TextMuted)).Selectable()
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if m.backupErr != "" {
		ui.Text(m.backupErr).Style(s.FontSize(11), s.TextColor(s.RGB(224, 49, 49))).Selectable()
	}
}
