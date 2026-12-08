package ui

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/laincat/nekophage/internal/presentation"
)

// The app's own settings: the appearance, where the data lives, the backup
// flows, and the way into the sources. It is a window of its own because these
// are not per-source choices; the source manager keeps those.
//
// Under the current acceptance the page only has to work: each item changes what
// it says and the change holds. Its layout is on the polish list.

// dialogParent is the window a file dialog belongs to: whichever of the two the
// action was taken in, so a backup the user started here does not open its
// picker behind another window.
func (a *App) dialogParent() *mygo.Window {
	if a.settingsWin != nil && !a.settingsWin.IsDestroyed() {
		return a.settingsWin
	}
	return a.manageWin
}

// openSettings shows the settings window, creating it the first time.
func (a *App) openSettings() {
	if a.settingsWin == nil || a.settingsWin.IsDestroyed() {
		a.settingsWin = presentation.NewWindow("设置", 720, 640, rerender(a.settingsPage_))
		a.settingsWin.Show()
		return
	}
	a.settingsWin.Show()
	a.settingsWin.Focus()
}

func (a *App) settingsPage_() {
	t := ui.Current().Theme()
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(0)).Children(func() {
		ui.Column().Style(style.Padding(16, 20), style.Gap(10)).Children(func() {
			a.settingsAppearance(t)
			ui.Divider()
			a.settingsDataDir(t)
			ui.Divider()
			a.settingsSources(t)
			ui.Divider()
			ui.Text("备份").Style(style.FontSize(13), style.FontWeight(style.Bold))
			a.backupSection(t)
		})
	})
}

// settingsAppearance is the choice that decides the window and page palettes:
// the same changeAppearance the header used to call, so there is one path.
func (a *App) settingsAppearance(t *ui.Theme) {
	a.mu.Lock()
	current := a.appearance
	a.mu.Unlock()
	ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Wrap(true)).Children(func() {
		ui.Text("外观").Style(style.FontSize(13), style.FontWeight(style.Bold))
		for _, source := range appearanceSources {
			source := source
			label := appearanceLabel(source)
			// The button says what it would choose, and the current one is the
			// primary: pressing it again is harmless.
			if source == current {
				ui.PrimaryButton(label).OnClick(func() { a.changeAppearance(source) })
				continue
			}
			ui.Button(label).OnClick(func() { a.changeAppearance(source) })
		}
	})
	ui.Text("外观会立刻应用到窗口和阅读器、播放器页面,并在下次启动时沿用。").
		Style(style.FontSize(11), style.TextColor(t.TextMuted))
}

// settingsDataDir shows where sources, the shelf and preferences are kept, and
// opens it in the desktop's file manager.
func (a *App) settingsDataDir(t *ui.Theme) {
	dir := a.core.DataDir()
	ui.Column().Style(style.Gap(6)).Children(func() {
		ui.Text("数据目录").Style(style.FontSize(13), style.FontWeight(style.Bold))
		ui.Text(dir).Style(style.FontSize(12), style.TextColor(t.TextMuted)).Selectable()
		ui.Row().Style(style.Gap(8)).Children(func() {
			ui.Button("打开数据目录").OnClick(func() {
				if err := openSystemURL(dir); err != nil {
					a.setNotice("打开数据目录失败:" + explain(err))
				}
			})
		})
	})
}

// settingsSources is the way into what the settings here do not cover: the
// installed sources, their own settings, logins and services.
func (a *App) settingsSources(t *ui.Theme) {
	ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Wrap(true)).Children(func() {
		ui.Text("漫画源").Style(style.FontSize(13), style.FontWeight(style.Bold))
		ui.Button("打开源管理").OnClick(func() { a.openManage() })
		count := len(a.core.Plugins())
		ui.Textf("已安装 %d 个源;单个源的设置、登录和服务在源管理里。", count).
			Style(style.FontSize(11), style.TextColor(t.TextMuted))
	})
}
