package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/laincat/nekophage/internal/presentation"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/laincat/nekophage/internal/archive"
	"github.com/laincat/nekophage/internal/core"
	"github.com/laincat/nekophage/internal/videoindex"
	"github.com/laincat/veneracat-core/plugin"
	"github.com/laincat/veneracat-core/subscription"
)

// manageState is the source manager window: install from a script URL or an
// index, see the installed sources, turn them on or off, remove them.
// recordCallback stores what one callback answered, under its own key.
//
// Per key rather than one message for the panel: a source declares several
// callbacks, and one shared line would put a press's result beside all of them.
func (m *manageState) recordCallback(settingKey, answer string, err error) {
	m.callbackBusy = ""
	if m.callbackMsgs == nil {
		m.callbackMsgs = map[string]string{}
	}
	switch {
	case err != nil:
		// The source's own words: "no network", "Login expired", or whatever it
		// chose.
		m.callbackMsgs[settingKey] = explain(err)
	case answer == "":
		m.callbackMsgs[settingKey] = "已完成"
	default:
		m.callbackMsgs[settingKey] = answer
	}
}

type manageState struct {
	sourceKind string
	scriptURL  string
	// A comic publication may split its list into a main track, an extended
	// track and MOD entries. One address per track, each remembered on its own,
	// so editing the extended list leaves the main one as typed.
	indexTracks  [laneCount]string
	tracksSeeded bool
	// The video subscription is a vcvideo.json document, not a comic index, so
	// it has its own address and its own rows. Sharing the comic rows would put
	// a video plugin in a list the comic list can install from.
	videoIndexURL  string
	videoRows      []videoindex.Row
	videoRowsTitle string
	busy           string
	errText        string
	notice         string
	// comicRows is the merged list, one row per key, each remembering the
	// track it came from. comicSelection is what a batch install may take; a
	// new listing seeds it with the preselection, which leaves MOD and
	// self-hosted entries unchecked. comicProblems are the documents and
	// entries that could not be read, each naming its track.
	comicRows      []comicTrackRow
	comicRowsTitle string
	comicSelection map[string]bool
	comicProblems  []string
	comicSummary   string
	removing       string

	// settingsFor is the source whose settings panel is open, with its
	// declaration and the values in force.
	settingsFor    string
	settings       []core.SourceSetting
	settingValues  map[string]json.RawMessage
	settingsBusy   bool
	settingsErr    string
	editingSetting string
	editText       string

	// A source may declare its own login, in one of three styles. Without these
	// the panel could not tell such a source from one that needs no account.
	// translations holds the UI strings the source declares for this locale.
	// A source writes `title: "domain"` and supplies the readable text here;
	// without it the panel shows the raw key.
	translations map[string]string

	account        core.AccountStyles
	accountUser    string
	accountPass    string
	accountCookies []string
	// accountFields holds the cookie names, read once when the panel opens: the
	// declaration lives in JS, so reading it per frame would eval every draw.
	accountFields []string
	// accountEditing is the cookie field being typed into.
	accountEditing int
	accountBusy    bool
	accountMessage string

	// A callback setting is a function inside the source: it cannot be carried
	// across the boundary, but the source can run it, so the panel offers a
	// button and shows what it said.
	callbackBusy string
	// Answers are per setting: one message for the whole panel would show the
	// result of a press next to every callback the source declares.
	callbackMsgs map[string]string

	// backupImport is an archive the user picked, waiting to be applied.
	backupImport *archive.Backup
	// backupCookies restores the official app's jar into source partitions.
	// Off by default: they are credentials.
	backupCookies bool
	backupSum     archive.Summary
	backupBusy    bool
	// The export half: where the file went, or why it did not.
	backupErr    string
	backupNotice string
	// backupDone, backupTotal and backupSource are the import's progress, so a
	// long import shows where it is.
	backupDone, backupTotal int
	backupSource            string
	// backupFailed is what the last import could not install: which source, why,
	// and whether trying again could help. It stays on screen until dismissed, so
	// the result can be read and checked, not only glimpsed in a notice.
	backupFailed []archive.FailedSource
	lifetime     context.Context
	cancel       context.CancelFunc
	mu           sync.Mutex
}

// openManage shows the window, creating it the first time.
func (a *App) openManage() {
	if a.manageWin == nil || a.manageWin.IsDestroyed() {
		a.manageWin = presentation.NewWindow("源管理", 860, 720, rerender(a.manageView))
		a.refreshServices()
		a.refreshCollections()
		a.manageWin.OnClosed(func() {
			a.closeServiceSupervisor()
			a.manage.mu.Lock()
			if a.manage.cancel != nil {
				a.manage.cancel()
				a.manage.lifetime, a.manage.cancel = nil, nil
			}
			a.manage.mu.Unlock()
		})
		a.manageWin.Show()
		return
	}
	a.manageWin.Show()
	a.manageWin.Focus()
}

// manageContext belongs to the open source manager. Closing it cancels
// downloads and index reads derived from this context.
func (a *App) manageContext() (context.Context, context.CancelFunc) {
	m := &a.manage
	m.mu.Lock()
	defer m.mu.Unlock()
	if a.manageWin == nil || a.manageWin.IsDestroyed() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return ctx, func() {}
	}
	if m.lifetime == nil {
		m.lifetime, m.cancel = context.WithCancel(context.Background())
	}
	return context.WithCancel(m.lifetime)
}

func (a *App) manageView() {
	c := ui.Current()
	t := c.Theme()
	m := &a.manage
	if m.sourceKind == "" {
		m.sourceKind = "漫画源"
	}
	a.seedIndexTracks()
	if m.videoIndexURL == "" {
		m.videoIndexURL = a.defaultVideoIndexURL
	}

	// The page scrolls as a whole: the three addresses, the backup block and the
	// lists do not fit one window, and a flex column that overflows shrinks its
	// lists to nothing rather than letting them be reached. Each list keeps its
	// own bound and scrolls inside it, so a long index is not built in full.
	ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			ui.Column().Style(style.Padding(16), style.Gap(8)).Children(func() {
				ui.Text("添加源").Style(style.FontSize(16), style.FontWeight(style.Bold))
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					kindSig := strSignal("manage-kind", func() string { return m.sourceKind })
					ui.Select(kindSig, []string{"漫画源", "小说源", "视频源", "Kazumi 规则"}).Style(style.Width(150)).Label("源类型").Disabled(m.busy != "").OnChange(func() {
						m.sourceKind = kindSig.Get()
					})
					urlSig := strSignal("manage-script-url", func() string { return m.scriptURL })
					ui.TextInput(urlSig).OnChange(func() {
						m.scriptURL = urlSig.Get()
					}).Placeholder("源文件链接 https://…").Style(style.Grow(1))
					ui.PrimaryButton("安装").Disabled(m.busy != "").OnClick(func() {
						defer bump()
						a.installScript(m.scriptURL)
					})
					ui.Button("从文件安装").Disabled(m.busy != "").OnClick(func() {
						defer bump()
						a.pickSourceFile()
					})
				})
				// One address per track: main, extended and MOD. Each is read on its
				// own, so a broken document costs its own track and not the others.
				for _, lane := range lanes {
					a.indexTrackRow(lane)
				}
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Button("读取订阅").Disabled(m.busy != "").OnClick(func() {
						defer bump()
						a.loadSubscriptions()
					})
					ui.Button(fmt.Sprintf("安装所选（%d）", a.selectedComicCount())).Disabled(m.busy != "" || a.selectedComicCount() == 0).OnClick(func() {
						defer bump()
						a.installSelectedComicRows()
					})
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("同名的源按 主 > 扩展 > MOD 取；MOD 与自托管条目默认不选。").Style(style.FontSize(11), style.TextColor(t.TextMuted), style.SingleLine(true))
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if m.comicSummary != "" {
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("读到的："+m.comicSummary).Style(style.FontSize(11), style.TextColor(t.TextMuted), style.SingleLine(true))
				}
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					videoSig := strSignal("manage-video-index-url", func() string { return m.videoIndexURL })
					ui.TextInput(videoSig).OnChange(func() {
						m.videoIndexURL = videoSig.Get()
					}).Placeholder("视频订阅 https://…/vcvideo.json").Style(style.Grow(1))
					ui.Button("读取视频订阅").Disabled(m.busy != "").OnClick(func() {
						defer bump()
						a.loadVideoIndex(m.videoIndexURL)
					})
					ui.Button("全部安装").Disabled(m.busy != "" || videoInstallableCount(m.videoRows) == 0).OnClick(func() {
						defer bump()
						a.installAllVideoEntries()
					})
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if m.errText != "" {
					ui.Text(m.errText).Style(style.TextColor(style.RGB(224, 49, 49)), style.FontSize(12)).Selectable()
				}
				a.backupSection(t)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if m.notice != "" {
					ui.Text(m.notice).Style(style.TextColor(style.Palette.TextMuted), style.FontSize(12))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if m.busy != "" {
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.Spinner()
						ui.Text(m.busy).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
				}
			})
			ui.Divider()

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(m.comicRows) > 0 {
				ui.Text(m.comicRowsTitle).Style(style.Padding(8, 16), style.FontSize(13), style.FontWeight(style.Bold))
				ui.List(m.comicRows, func(row comicTrackRow) string { return row.Key }, func(row comicTrackRow, r ui.ListRow) {
					a.indexRow(t, row)
				}).Style(style.MaxHeight(320), style.NoShrink(true))
				ui.Divider()
			}

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(m.comicProblems) > 0 {
				ui.Column().Style(style.Padding(6, 16), style.Gap(2)).Children(func() {
					ui.Textf("有 %d 处没能读出来（其余条目仍可安装）", len(m.comicProblems)).Style(style.FontSize(12), style.TextColor(style.RGB(230, 140, 0)))
					for _, line := range m.comicProblems {
						// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(line).Style(style.FontSize(11), style.TextColor(t.TextMuted)).Selectable()
					}
				})
				ui.Divider()
			}

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(m.videoRows) > 0 {
				ui.Text(m.videoRowsTitle).Style(style.Padding(8, 16), style.FontSize(13), style.FontWeight(style.Bold))
				ui.List(m.videoRows, func(row videoindex.Row) string { return row.Plugin.Key }, func(row videoindex.Row, r ui.ListRow) {
					a.videoIndexRow(t, row)
				}).Style(style.MaxHeight(240))
				ui.Divider()
			}

			a.settingsPanel(t)

			a.collectionsSection(t)

			a.servicesSection(t)

			installed := a.lib.Sources()
			ui.Textf("已安装 %d 个源", len(installed)).Style(style.Padding(8, 16), style.FontSize(13), style.FontWeight(style.Bold))
			ui.List(installed, func(rec plugin.Record) string { return rec.Key }, func(rec plugin.Record, r ui.ListRow) {
				a.sourceRow(t, rec)
			}).Style(style.MaxHeight(360), style.NoShrink(true)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(installed) == 0 {
					ui.Text("还没有安装源。").Style(style.Padding(12, 16), style.TextColor(style.Palette.TextMuted))
				}
			})
		})
	})
}

// indexTrackRow is one address of the comic subscription: the track's name, then
// the address as typed. Each track keeps its own value, so editing the extended
// list leaves the main one as it was.
func (a *App) indexTrackRow(lane subscriptionLane) {
	m := &a.manage
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(lane.title()).Style(style.Width(56), style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		indexSig := strSignal("manage-index-url-"+lane.key(), func() string { return m.indexTracks[lane] })
		ui.TextInput(indexSig).OnChange(func() {
			m.indexTracks[lane] = indexSig.Get()
		}).Placeholder("漫画订阅 https://…/" + lane.exampleFile()).Style(style.Grow(1))
	})
}

func (a *App) indexRow(t *ui.Theme, row comicTrackRow) {
	m := &a.manage
	ui.Row().Style(style.Padding(6, 16), style.Gap(10), style.Align(style.Center)).Children(func() {
		// A tick is what a batch install takes. Self-hosted entries have none:
		// the address in the index is an example instance, so they are only
		// installed by hand.
		if row.selectable() {
			pick := boolSignal("comic-pick:"+row.Key, func() bool { return m.comicSelection[row.Key] })
			ui.Checkbox(pick, "").OnChange(func() {
				if m.comicSelection == nil {
					m.comicSelection = map[string]bool{}
				}
				m.comicSelection[row.Key] = pick.Get()
				bump()
			})
		}
		ui.Column().Style(style.Gap(2), style.Grow(1)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Text(row.Name).Style(style.SingleLine(true))
				if row.SelfHosted {
					ui.Text("自托管").Style(style.FontSize(10), style.TextColor(style.Palette.Accent))
				}
			})
			detail := fmt.Sprintf("v%s · %s · %s", row.Version, row.Lane.title(), statusText(row.Row))
			if row.SelfHosted {
				detail += " · 自托管实例，需手动安装"
			}
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(detail).Style(style.FontSize(11), style.TextColor(t.TextMuted), style.SingleLine(true))
		})
		switch row.Status {
		case subscription.StatusNew, subscription.StatusUpdate:
			label := "安装"
			if row.Status == subscription.StatusUpdate {
				label = "更新"
			}
			if row.SelfHosted {
				label = "手动安装"
			}
			ui.Button(label).OnClick(func() {
				defer bump()
				a.installComicRows([]comicTrackRow{row})
			})
		case subscription.StatusInstalled:
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("已安装").Style(style.FontSize(11), style.TextColor(t.TextMuted))
		case subscription.StatusOther:
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("已从其他订阅安装").Style(style.FontSize(11), style.TextColor(t.TextMuted))
		case subscription.StatusTooNew:
			ui.Text("需要更新 App").Style(style.FontSize(11), style.TextColor(style.RGB(230, 140, 0)))
		}
	})
}

func statusText(row subscription.Row) string {
	switch row.Status {
	case subscription.StatusUpdate:
		return "可更新"
	case subscription.StatusInstalled:
		return "已安装"
	case subscription.StatusOther:
		return "来自其他订阅"
	case subscription.StatusTooNew:
		return "需要更新 App"
	default:
		return "未安装"
	}
}

func (a *App) videoIndexRow(t *ui.Theme, row videoindex.Row) {
	p := row.Plugin
	ui.Row().Style(style.Padding(6, 16), style.Gap(10), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Gap(2), style.Grow(1)).Children(func() {
			ui.Text(p.Name).Style(style.SingleLine(true))
			detail := fmt.Sprintf("%s · v%s · %s", p.Key, p.Version, sourceKindLabel(row.Kind))
			if row.Status == subscription.StatusUpdate && row.InstalledVersion != "" {
				detail += "（已装 v" + row.InstalledVersion + "）"
			}
			detail += " · " + videoStatusText(row)
			if row.Bytes > 0 {
				detail += fmt.Sprintf(" · %d 字节", row.Bytes)
			}
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(detail).Style(style.FontSize(11), style.TextColor(t.TextMuted), style.SingleLine(true))
			if row.Problem != "" {
				ui.Text(row.Problem).Style(style.FontSize(11), style.TextColor(style.RGB(230, 140, 0)))
			}
			if p.Deprecated {
				ui.Text("作者已标记为弃用").Style(style.FontSize(11), style.TextColor(style.RGB(230, 140, 0)))
			}
		})
		switch {
		case row.Problem != "":
			// The row itself says why it cannot be installed, so there is no
			// button that would only fail.
		case row.Status == subscription.StatusNew || row.Status == subscription.StatusUpdate:
			label := "安装"
			if row.Status == subscription.StatusUpdate {
				label = "更新"
			}
			ui.Button(label).OnClick(func() {
				defer bump()
				a.installVideoEntry(row)
			})
		case row.Status == subscription.StatusInstalled:
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("已安装").Style(style.FontSize(11), style.TextColor(t.TextMuted))
		case row.Status == subscription.StatusTooNew:
			ui.Text("需要更新 App").Style(style.FontSize(11), style.TextColor(style.RGB(230, 140, 0)))
		}
	})
}

// videoStatusText is the row's state in the words the comic rows use.
func videoStatusText(row videoindex.Row) string {
	if row.Problem != "" {
		return "不能安装"
	}
	switch row.Status {
	case subscription.StatusUpdate:
		return "可更新"
	case subscription.StatusInstalled:
		return "已安装"
	case subscription.StatusTooNew:
		return "需要更新 App"
	default:
		return "未安装"
	}
}

// videoInstallableRow is a row "全部安装" may try: no stated problem, and the
// index version is not already on disk.
func videoInstallableRow(row videoindex.Row) bool {
	return row.Problem == "" && (row.Status == subscription.StatusNew || row.Status == subscription.StatusUpdate)
}

func videoInstallableCount(rows []videoindex.Row) int {
	n := 0
	for _, row := range rows {
		if videoInstallableRow(row) {
			n++
		}
	}
	return n
}

func (a *App) sourceRow(t *ui.Theme, rec plugin.Record) {
	key, name, version := rec.Key, rec.Name, rec.Version
	ui.Row().Style(style.Padding(6, 16), style.Gap(10), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Gap(2), style.Grow(1)).Children(func() {
			ui.Text(name).Style(style.SingleLine(true))
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%s · %s · v%s", sourceKindLabel(rec.Type), key, version).Style(style.FontSize(11), style.TextColor(t.TextMuted), style.SingleLine(true))
		})
		onSig := boolSignal("source-on:"+key, func() bool { return rec.Enabled })
		ui.Switch(onSig, "启用").OnChange(func() {
			on := onSig.Get()
			go func() {
				ctx, cancel := a.manageContext()
				defer cancel()
				ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
				defer cancel()
				err := a.lib.SetEnabled(ctx, key, on)
				a.manageWin.Update(func() {
					defer bump()
					a.manage.done(err, "")
					a.refreshSources()
				})
			}()
		})
		if rec.Type == plugin.TypeComic || rec.Type == plugin.TypeVideoJS {
			ui.Button("设置").OnClick(func() {
				defer bump()
				a.openSourceSettings(key)
			})
		}
		if rec.Type == plugin.TypeComic || rec.Type == plugin.TypeVideoJS || rec.Type == plugin.TypeNovelJS || rec.Type == plugin.TypeKazumi {
			ui.Button("查看源码").Key("source-code:" + key).OnClick(func() {
				defer bump()
				a.openSourceCode(key)
			})
		}
		if a.manage.removing == key {
			ui.Spinner()
		} else {
			ui.Button("删除").OnClick(func() {
				defer bump()
				a.manage.removing = key
				go func() {
					ctx, cancel := a.manageContext()
					defer cancel()
					ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
					defer cancel()
					err := a.lib.Remove(ctx, key)
					a.manageWin.Update(func() {
						defer bump()
						a.manage.removing = ""
						a.manage.done(err, "已删除 "+key)
						a.refreshSources()
					})
				}()
			})
		}
	})
}

// --- actions ---

func (a *App) installScript(rawURL string) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return
	}
	typ := a.manage.installType()
	a.manage.start("正在下载源文件…")
	go func() {
		ctx, cancel := a.manageContext()
		defer cancel()
		ctx, cancel = context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		rec, err := a.lib.InstallTypedURL(ctx, typ, rawURL)
		a.manageWin.Update(func() {
			defer bump()
			if err != nil {
				a.manage.done(err, "")
				return
			}
			a.manage.done(nil, "已安装 "+rec.Name)
			a.manage.scriptURL = ""
			a.refreshSources()
			if a.videoWin != nil {
				a.videoWin.Update(bump)
			}
		})
	}()
}

// loadSubscriptions reads every filled comic track and lists what they hold. It
// reads on its own goroutine, so a slow or dead address does not hold the
// window. One document failing is a problem of that document; the rows the
// other tracks listed are still shown and installable.
func (a *App) loadSubscriptions() {
	a.seedIndexTracks()
	filled := 0
	for _, lane := range lanes {
		if strings.TrimSpace(a.manage.indexTracks[lane]) != "" {
			filled++
		}
	}
	if filled == 0 {
		return
	}
	addresses := a.indexAddresses()
	a.manage.start("正在读取订阅…")
	go func() {
		ctx, cancel := a.manageContext()
		defer cancel()
		ctx, cancel = context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		rows, docs, problems := a.readTracksNow(ctx, addresses)
		a.manageWin.Update(func() {
			defer bump()
			m := &a.manage
			m.busy = ""
			a.applyListing(rows, docs, problems)
			m.errText = ""
			if len(problems) > 0 {
				m.notice = fmt.Sprintf("有 %d 处没能读出来，其余条目仍可安装", len(problems))
				return
			}
			m.notice = trackSummary(docs)
		})
	}()
}

// applyListing puts a freshly read listing on the manager and seeds the
// selection it starts with. Called on the window's goroutine.
func (a *App) applyListing(rows []comicTrackRow, docs []laneDocument, problems []string) {
	m := &a.manage
	m.comicRows = rows
	m.comicProblems = problems
	m.comicSelection = preselectedKeys(rows)
	m.comicRowsTitle = fmt.Sprintf("订阅中的源（%d 个）", len(rows))
	m.comicSummary = trackSummary(docs)
	for _, row := range rows {
		setBoolSignal("comic-pick:"+row.Key, m.comicSelection[row.Key])
	}
}

// selectedComicCount is what 安装所选 would take now.
func (a *App) selectedComicCount() int {
	m := &a.manage
	n := 0
	for _, row := range m.comicRows {
		if row.selectable() && m.comicSelection[row.Key] {
			n++
		}
	}
	return n
}

// installSelectedComicRows installs every ticked row and then re-reads the
// tracks: the statuses are Core's answer rather than a guess.
func (a *App) installSelectedComicRows() {
	m := &a.manage
	todo := make([]comicTrackRow, 0, len(m.comicSelection))
	for _, row := range m.comicRows {
		if row.selectable() && m.comicSelection[row.Key] {
			todo = append(todo, row)
		}
	}
	a.installComicRows(todo)
}

func (a *App) installComicRows(todo []comicTrackRow) {
	if len(todo) == 0 {
		return
	}
	addresses := a.indexAddresses()
	a.manage.start(fmt.Sprintf("正在安装 %d 个源…", len(todo)))
	go func() {
		installed := 0
		failures := make([]string, 0, len(todo))
		for i, row := range todo {
			ctx, cancel := a.manageContext()
			if ctx.Err() != nil {
				cancel()
				break
			}
			ctx, cancel = context.WithTimeout(ctx, 120*time.Second)
			name := row.Name
			a.manageWin.Update(func() {
				defer bump()
				a.manage.busy = fmt.Sprintf("正在安装 %d/%d：%s", i+1, len(todo), name)
			})
			_, err := a.lib.InstallEntry(ctx, row.Entry, row.IndexURL)
			cancel()
			if err != nil {
				log.Printf("nekophage: 源 %s 安装失败：%v", row.Key, err)
				failures = append(failures, name+"："+err.Error())
				continue
			}
			installed++
		}
		notice := fmt.Sprintf("已安装 %d 个源", installed)
		if len(failures) > 0 {
			notice = fmt.Sprintf("已安装 %d 个源，%d 个没装上", installed, len(failures))
		}
		ctx, cancel := a.manageContext()
		defer cancel()
		ctx, cancel = context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		rows, docs, problems := a.readTracksNow(ctx, addresses)
		a.manageWin.Update(func() {
			defer bump()
			m := &a.manage
			m.busy = ""
			a.applyListing(rows, docs, problems)
			m.notice = notice
			m.errText = strings.Join(failures, "\n")
			a.refreshSources()
		})
	}()
}

// loadVideoIndex reads a vcvideo.json subscription and lists its entries. It
// is a separate document from the comic index, so it reads into its own rows.
func (a *App) loadVideoIndex(rawURL string) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return
	}
	a.manage.start("正在读取视频订阅…")
	go func() {
		ctx, cancel := a.manageContext()
		defer cancel()
		ctx, cancel = context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		idx, rows, err := videoindex.Read(ctx, a.core, rawURL, a.lib.Sources())
		a.manageWin.Update(func() {
			defer bump()
			m := &a.manage
			m.busy = ""
			if err != nil {
				m.done(err, "")
				return
			}
			// The address is remembered for this run, the way the comic index is:
			// reopening the manager offers what the user last used.
			a.defaultVideoIndexURL = rawURL
			m.videoIndexURL = rawURL
			m.videoRows = rows
			m.videoRowsTitle = "视频订阅：" + idx.Name
			m.errText = ""
			m.notice = fmt.Sprintf("视频订阅里有 %d 个源", len(rows))
		})
	}()
}

// installVideoEntry installs one entry of the video subscription. The index's
// address is not needed here: the row already holds the resolved script URL and
// the digests, and the persisted install path takes them one entry at a time.
func (a *App) installVideoEntry(row videoindex.Row) {
	a.manage.start("正在安装 " + row.Plugin.Name + "…")
	go func() {
		ctx, cancel := a.manageContext()
		defer cancel()
		ctx, cancel = context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		rec, err := videoindex.Install(ctx, a.core, a.lib, row)
		a.manageWin.Update(func() {
			defer bump()
			if err != nil {
				a.manage.done(err, "")
				return
			}
			a.manage.done(nil, "已安装 "+rec.Name)
			a.manage.markVideoInstalled(rec)
			a.refreshSources()
			a.refreshVideoWindow()
		})
	}()
}

// installAllVideoEntries installs every row the index offers and this client
// can take, one at a time: the registry is one shared namespace, and a failure
// on one source must not stop the rest.
func (a *App) installAllVideoEntries() {
	todo := make([]videoindex.Row, 0, len(a.manage.videoRows))
	for _, row := range a.manage.videoRows {
		if videoInstallableRow(row) {
			todo = append(todo, row)
		}
	}
	if len(todo) == 0 {
		return
	}
	a.manage.start("正在安装视频源…")
	go func() {
		installed := 0
		var failures []string
		for i, row := range todo {
			ctx, cancel := a.manageContext()
			if ctx.Err() != nil {
				cancel()
				break
			}
			ctx, cancel = context.WithTimeout(ctx, 120*time.Second)
			name := row.Plugin.Name
			a.manageWin.Update(func() {
				defer bump()
				a.manage.busy = fmt.Sprintf("正在安装 %d/%d：%s", i+1, len(todo), name)
			})
			rec, err := videoindex.Install(ctx, a.core, a.lib, row)
			cancel()
			if err != nil {
				log.Printf("nekophage: 视频源 %s 安装失败：%v", row.Plugin.Key, err)
				failures = append(failures, name+"："+err.Error())
				continue
			}
			installed++
			a.manageWin.Update(func() {
				defer bump()
				a.manage.markVideoInstalled(rec)
				a.refreshSources()
				a.refreshVideoWindow()
			})
		}
		a.manageWin.Update(func() {
			defer bump()
			m := &a.manage
			m.busy = ""
			if len(failures) > 0 {
				m.errText = strings.Join(failures, "\n")
				m.notice = fmt.Sprintf("已安装 %d 个视频源，%d 个没装上", installed, len(failures))
				return
			}
			m.errText = ""
			m.notice = fmt.Sprintf("已安装 %d 个视频源", installed)
		})
	}()
}

// markVideoInstalled turns the row that was just installed into an installed
// row, so the list does not re-read the index for one file.
func (m *manageState) markVideoInstalled(rec *plugin.Record) {
	if rec == nil {
		return
	}
	for i := range m.videoRows {
		row := &m.videoRows[i]
		if row.Plugin.Key != rec.Key {
			continue
		}
		row.InstalledVersion = rec.Version
		row.Problem = ""
		row.Status = subscription.StatusInstalled
	}
}

// refreshVideoWindow redraws the video window so a source installed here shows
// up in its list at once.
func (a *App) refreshVideoWindow() {
	if a.videoWin != nil && !a.videoWin.IsDestroyed() {
		a.videoWin.Update(bump)
	}
}

// pickSourceFile captures the selected kind before the dialog opens, then
// imports off the UI thread through the same durable path as URL installs.
func (a *App) pickSourceFile() {
	typ := a.manage.installType()
	a.manage.start("正在选择源文件…")
	go func() {
		extensions := []string{"js"}
		if typ == plugin.TypeKazumi {
			extensions = []string{"json"}
		}
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.manageWin, Title: "选择" + sourceKindLabel(typ),
			Filters: []mygo.FileFilter{{Name: sourceKindLabel(typ), Extensions: extensions}},
		})
		if err != nil || len(paths) == 0 {
			a.manageWin.Update(func() { defer bump(); a.manage.done(err, "") })
			return
		}
		ctx, cancel := a.manageContext()
		defer cancel()
		ctx, cancel = context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		rec, err := a.lib.InstallFile(ctx, typ, paths[0])
		a.manageWin.Update(func() {
			defer bump()
			if err != nil {
				a.manage.done(err, "")
				return
			}
			a.manage.done(nil, "已安装 "+rec.Name)
			a.refreshSources()
			if a.videoWin != nil {
				a.videoWin.Update(bump)
			}
		})
	}()
}

func (m *manageState) installType() plugin.Type {
	switch m.sourceKind {
	case "小说源":
		return plugin.TypeNovelJS
	case "视频源":
		return plugin.TypeVideoJS
	case "Kazumi 规则":
		return plugin.TypeKazumi
	default:
		return plugin.TypeComic
	}
}

func sourceKindLabel(typ plugin.Type) string {
	switch typ {
	case plugin.TypeNovelJS:
		return "小说源"
	case plugin.TypeVideoJS:
		return "视频源"
	case plugin.TypeKazumi:
		return "Kazumi 规则"
	case plugin.TypeBuiltin:
		return "内置视频源"
	default:
		return "漫画源"
	}
}

// --- state helpers ---

func (m *manageState) start(what string) { m.busy, m.errText, m.notice = what, "", "" }

// done records the result of an action: an error, or a notice.
func (m *manageState) done(err error, notice string) {
	m.busy = ""
	if err != nil {
		m.errText, m.notice = explain(err), ""
		return
	}
	m.errText = ""
	m.notice = notice
}

// backupSection shows the import flow: pick an official .venera backup, see
// what it holds, then apply what this app can.
func (a *App) backupSection(t *ui.Theme) {
	m := &a.manage
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if m.backupImport == nil {
		// Export sits beside import: what a backup is for, in both directions.
		a.exportRow(t)
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Button("导入 .venera 备份").Disabled(m.backupBusy || m.busy != "").OnClick(func() {
				defer bump()
				a.pickBackup()
			})
			// Asked before the file is read, because the plan is built with or
			// without cookies. Off by default: they are credentials.
			cookiesSig := boolSignal("backup-cookies", func() bool { return m.backupCookies })
			ui.Checkbox(cookiesSig, "同时恢复登录状态(Cookie)").OnChange(func() {
				m.backupCookies = cookiesSig.Get()
			})
			if m.backupBusy && m.backupTotal > 0 {
				ui.Textf("正在导入 %d/%d：%s", m.backupDone, m.backupTotal, m.backupSource).Style(style.FontSize(12))
			}
			if len(m.backupFailed) > 0 {
				a.backupFailedList()
			}
			if m.backupBusy {
				ui.Spinner()
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("正在读取备份…").Style(style.FontSize(12), style.TextColor(t.TextMuted))
			}
		})
		return
	}

	sum := m.backupSum
	b := m.backupImport
	ui.Column().Style(style.Padding(8, 0), style.Gap(2)).Children(func() {
		ui.Text("备份内容").Style(style.FontSize(13), style.FontWeight(style.Bold))
		ui.Textf("漫画源 %d 个(其中带数据 %d)", sum.Sources, sum.WithData).Style(style.FontSize(12))
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("阅读历史 %d 条 · 收藏夹 %d 个/%d 条 · 图片收藏 %d 条", sum.History, sum.FavoriteFolders, sum.FavoriteItems, sum.ImageFavorites).Style(style.FontSize(12), style.TextColor(t.TextMuted))
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("搜索历史 %d 条 · 设置 %d 项", sum.SearchHistory, sum.Settings).Style(style.FontSize(12), style.TextColor(t.TextMuted))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if sum.Unresolved > 0 {
			ui.Textf("有 %d 组记录认不出来源,无法匹配到具体源", sum.Unresolved).Style(style.FontSize(12), style.TextColor(style.RGB(230, 140, 0)))
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, w := range sum.Warnings {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(w).Style(style.FontSize(11), style.TextColor(t.TextMuted))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if m.backupCookies && len(b.Plan.Cookies) > 0 {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("会把 %d 条登录状态写入 %s(每条 cookie 只在该源访问同名域名时送出)",
				len(b.Plan.Cookies), strings.Join(b.Plan.CookieTargets, "、")).Style(style.FontSize(11), style.TextColor(t.TextMuted))
		} else if len(b.Content.Cookies) > 0 {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("备份里有 %d 条登录状态,当前不导入。", len(b.Content.Cookies)).Style(style.FontSize(11), style.TextColor(t.TextMuted))
		}
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("会导入漫画源脚本、源数据、阅读历史、收藏、搜索历史与图片收藏;设置还只读。").Style(style.FontSize(11), style.TextColor(t.TextMuted))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if sum.History > 0 || sum.FavoriteItems > 0 {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("其中可还原:阅读记录 %d 条、收藏 %d 部(其余因来源未识别暂时跳过)", sum.History, sum.FavoriteItems).Style(style.FontSize(11), style.TextColor(t.TextMuted))
		}
		ui.Row().Style(style.Gap(8)).Children(func() {
			ui.PrimaryButton("导入源与数据").Disabled(m.backupBusy).OnClick(func() {
				defer bump()
				a.applyBackup()
			})
			// TODO(mygo 1.0): this handler changes m.backupImport, m.backupSum, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button("取消").Disabled(m.backupBusy).OnClick(func() {
				defer bump()
				m.backupImport, m.backupSum = nil, archive.Summary{}
			})
		})
	})
	if len(m.backupFailed) > 0 {
		a.backupFailedList()
	}
}

// backupFailedList shows the sources an import could not install: the key, the
// reason the installer gave, and whether it is worth trying again. A script that
// was refused will be refused again; a download that timed out may not be.
func (a *App) backupFailedList() {
	m := &a.manage
	retryable := 0
	for _, failed := range m.backupFailed {
		if failed.Retryable {
			retryable++
		}
	}
	ui.Column().Style(style.Padding(8, 0), style.Gap(4)).Children(func() {
		ui.Textf("没能安装的源（%d）", len(m.backupFailed)).Style(style.FontSize(13), style.FontWeight(style.Bold))
		for _, failed := range m.backupFailed {
			failed := failed
			kind := "不可重试"
			if failed.Retryable {
				kind = "可重试"
			}
			ui.Textf("%s · %s · %s", failed.Key, kind, failed.Reason).
				Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted)).Selectable()
		}
		ui.Row().Style(style.Gap(8)).Children(func() {
			if retryable > 0 {
				ui.Button("重试可恢复的源").Disabled(m.backupBusy).OnClick(func() {
					defer bump()
					if m.backupImport != nil {
						a.applyBackup()
					}
				})
			}
			ui.Button("知道了").OnClick(func() {
				defer bump()
				m.backupFailed = nil
			})
		})
	})
}

// pickBackup asks for the file and reads it off the interface's thread.
func (a *App) pickBackup() {
	a.manage.backupBusy = true
	a.manage.backupFailed = nil
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  a.dialogParent(),
			Title:   "选择 .venera 备份",
			Filters: []mygo.FileFilter{{Name: "Venera 备份", Extensions: []string{"venera", "zip"}}},
		})
		if err != nil || len(paths) == 0 {
			a.manageWin.Update(func() { defer bump(); a.manage.backupBusy = false })
			return
		}
		ctx, cancel := a.manageContext()
		defer cancel()
		ctx, cancel = context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		known := make([]string, 0, len(a.lib.Sources()))
		for _, s := range a.lib.Sources() {
			known = append(known, s.Key)
		}
		b, err := archive.Read(ctx, paths[0], known, archive.Options{Cookies: a.manage.backupCookies})
		a.manageWin.Update(func() {
			defer bump()
			m := &a.manage
			m.backupBusy = false
			if err != nil {
				m.done(err, "")
				return
			}
			m.backupImport = b
			m.backupSum = b.Summarize()
			m.errText, m.notice = "", ""
		})
	}()
}

// applyBackup installs the archive's sources and writes their data.
func (a *App) applyBackup() {
	m := &a.manage
	b := m.backupImport
	if b == nil {
		return
	}
	m.backupBusy = true
	m.errText, m.notice = "", ""
	go func() {
		ctx, cancel := a.manageContext()
		defer cancel()
		ctx, cancel = context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		result, firstErr := archive.ApplyWithProgress(ctx, b, a.lib, a.shelf, a.searches, func(p archive.Progress) {
			// The window is not redrawn until this returns, so the progress is
			// pushed as it happens: an import of many sources would otherwise
			// look like a still window that suddenly finished.
			if a.manageWin == nil {
				return
			}
			a.manageWin.Update(func() {
				m := &a.manage
				m.backupDone, m.backupTotal, m.backupSource = p.Done, p.Total, p.Source
				bump()
			})
		})
		a.manageWin.Update(func() {
			defer bump()
			m := &a.manage
			m.backupBusy = false
			m.backupDone, m.backupTotal, m.backupSource = 0, 0, ""
			if len(result.Failed) == 0 {
				m.backupImport, m.backupSum = nil, archive.Summary{}
			}
			if firstErr != nil {
				// The sources that did not install are named in the failure
				// itself, which the notice shows whole.
				m.done(firstErr, "")
			} else if len(result.Failed) > 0 {
				// The list is kept for the section to draw: a notice that scrolls
				// away is not something a user can act on.
				m.backupFailed = result.Failed
				for _, failed := range result.Failed {
					log.Printf("nekophage: 未能安装源 %s（可重试=%v）：%s", failed.Key, failed.Retryable, failed.Reason)
				}
				m.done(nil, fmt.Sprintf("已导入 %d 个源；%d 个没装上，原因见下方列表", result.Sources, len(result.Failed)))
			} else {
				notice := fmt.Sprintf("已导入 %d 个源、%d 项源数据、%d 条阅读记录、%d 部收藏、%d 条搜索历史、%d 张图片",
					result.Sources, result.Fields, result.History, result.Favourites, result.Searches, result.Pages)
				if result.Cookies > 0 {
					notice += fmt.Sprintf("、%d 条登录状态", result.Cookies)
				}
				m.done(nil, notice)
			}
			a.refreshSources()
		})
	}()
}
