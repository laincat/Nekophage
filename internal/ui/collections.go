package ui

import (
	"context"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/laincat/nekophage/internal/collections"
)

// userAgent is what the collection store tells servers this client is. The
// build sets it once; the default keeps a test honest.
var userAgent = "Nekophage"

// SetUserAgent records the client identity for collection requests.
func SetUserAgent(value string) {
	if value != "" {
		userAgent = value
	}
}

// collectionPanel is the state of the shared-source collection section: the
// subscriptions on disk, what each one offers, and the last result.
type collectionPanel struct {
	url        string
	rows       []collections.View
	installing string
	busy       string
	errText    string
	notice     string
}

func (a *App) openCollections() (*collections.Manager, error) {
	return a.collectionManager, a.collectionErr
}

// refreshCollections reads the subscriptions from disk.
func (a *App) refreshCollections() {
	m, err := a.openCollections()
	if err != nil {
		a.mu.Lock()
		a.cols.errText = explain(err)
		a.mu.Unlock()
		return
	}
	rows, listErr := m.List(collections.Platform(), collections.Capabilities())
	a.mu.Lock()
	defer a.mu.Unlock()
	if listErr != nil {
		a.cols.errText = explain(listErr)
		return
	}
	a.cols.rows = rows
}

// collectionsSection draws the subscriptions and their entries.
func (a *App) collectionsSection(t *ui.Theme) {
	p := &a.cols
	ui.Divider()
	ui.Row().Style(s.Padding(8, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Textf("统一源合集 %d 个", len(p.rows)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Grow(1))
	})
	ui.Row().Style(s.Padding(0, 16, 8, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
		urlSig := strSignal("collection-url", func() string { return p.url })
		ui.TextInput(urlSig).OnChange(func() {
			p.url = urlSig.Get()
		}).Placeholder("合集链接 https://…/source.json").Style(s.Grow(1))
		ui.PrimaryButton("订阅").Disabled(p.busy != "").Key("collection-follow").OnClick(func() {
			defer bump()
			a.followCollection()
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.errText != "" {
		ui.Text(p.errText).Style(s.Padding(0, 16), s.TextColor(s.RGB(224, 49, 49)), s.FontSize(12)).Selectable()
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.notice != "" {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(p.notice).Style(s.Padding(0, 16), s.TextColor(t.TextMuted), s.FontSize(12)).Selectable()
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.busy != "" {
		ui.Row().Style(s.Padding(0, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spinner()
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(p.busy).Style(s.FontSize(12), s.TextColor(t.TextMuted))
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(p.rows) == 0 {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("还没有订阅合集。").Style(s.Padding(6, 16), s.TextColor(t.TextMuted), s.FontSize(12))
		return
	}
	ui.ScrollView().Style(s.MaxHeight(185)).Children(func() {
		for _, view := range p.rows {
			a.collectionGroup(t, view)
		}
	})
}

// collectionGroup draws one subscription and its entries.
func (a *App) collectionGroup(t *ui.Theme, view collections.View) {
	ui.Row().Style(s.Padding(6, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(view.Name).Style(s.SingleLine(true))
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(view.ID+" · "+view.URL).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
		})
		ui.Button("刷新").Key("collection-refresh:" + view.ID).OnClick(func() {
			defer bump()
			a.refreshCollection(view.ID)
		})
		ui.Button("取消订阅").Key("collection-unfollow:" + view.ID).OnClick(func() {
			defer bump()
			a.unfollowCollection(view.ID)
		})
	})
	for _, entry := range view.Entries {
		a.collectionEntry(t, view, entry)
	}
}

// collectionEntry draws one entry: what it is, whether this client can install
// it, and the install button when it can.
func (a *App) collectionEntry(t *ui.Theme, view collections.View, entry collections.Entry) {
	key := view.ID + "/" + entry.ID
	ui.Row().Style(s.Padding(4, 32), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(entry.Name).Style(s.FontSize(12), s.SingleLine(true))
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(entryLine(entry)).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.SingleLine(true))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.cols.installing == key {
			ui.Spinner()
			return
		}
		if !collections.CanInstall(entry) {
			return
		}
		ui.Button("安装").Key("collection-install:" + key).OnClick(func() {
			defer bump()
			a.installCollectionEntry(view.ID, entry.ID)
		})
	})
}

// entryLine is what an entry row says: kind, status and why it cannot be
// installed here.
func entryLine(entry collections.Entry) string {
	parts := []string{entry.Kind, entry.Status}
	if entry.Key != "" {
		parts = append(parts, "key "+entry.Key)
	}
	if !entry.Compatible {
		parts = append(parts, "不支持:缺 "+strings.Join(entry.Missing, ","))
	}
	return strings.Join(parts, " · ")
}

// followCollection subscribes to the URL in the field.
func (a *App) followCollection() {
	raw := strings.TrimSpace(a.cols.url)
	if raw == "" {
		a.mu.Lock()
		a.cols.errText = "合集链接不能为空"
		a.mu.Unlock()
		return
	}
	a.colsStart("正在订阅合集…")
	go func() {
		m, err := a.openCollections()
		if err == nil {
			ctx, cancel := a.manageContext()
			defer cancel()
			ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
			defer cancel()
			err = m.Follow(ctx, raw)
		}
		a.manageWin.Update(func() {
			defer bump()
			a.colsDone(err, "")
			if err == nil {
				a.cols.notice = "已订阅 " + raw
				a.cols.url = ""
			}
			a.refreshCollections()
		})
	}()
}

// refreshCollection refetches one subscription.
func (a *App) refreshCollection(id string) {
	a.colsStart("正在刷新 " + id + "…")
	go func() {
		m, err := a.openCollections()
		if err == nil {
			ctx, cancel := a.manageContext()
			defer cancel()
			ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
			defer cancel()
			err = m.Refresh(ctx, id)
		}
		a.manageWin.Update(func() {
			defer bump()
			a.colsDone(err, "已刷新 "+id)
			a.refreshCollections()
		})
	}()
}

// unfollowCollection forgets one subscription.
func (a *App) unfollowCollection(id string) {
	a.colsStart("正在取消订阅…")
	go func() {
		m, err := a.openCollections()
		if err == nil {
			err = m.Unfollow(id)
		}
		a.manageWin.Update(func() {
			defer bump()
			a.colsDone(err, "已取消订阅 "+id)
			a.refreshCollections()
		})
	}()
}

// installCollectionEntry installs one entry of a subscription.
func (a *App) installCollectionEntry(collectionID, entryID string) {
	key := collectionID + "/" + entryID
	a.mu.Lock()
	a.cols.installing = key
	a.cols.busy, a.cols.errText, a.cols.notice = "正在安装 "+entryID+"…", "", ""
	a.mu.Unlock()
	go func() {
		m, err := a.openCollections()
		var notice string
		if err == nil {
			ctx, cancel := a.manageContext()
			defer cancel()
			ctx, cancel = context.WithTimeout(ctx, 120*time.Second)
			defer cancel()
			if _, err = collections.InstallEntry(ctx, m, collectionID, entryID, a.core.DataDir(), a.lib); err == nil {
				notice = "已安装 " + entryID
			}
		}
		a.manageWin.Update(func() {
			defer bump()
			a.cols.installing = ""
			a.cols.busy = ""
			if err != nil {
				a.cols.errText = explain(err)
				a.cols.notice = ""
				return
			}
			a.cols.errText = ""
			a.cols.notice = notice
			a.refreshServices()
			a.refreshSources()
		})
	}()
}

// colsStart marks what the collection section is doing.
func (a *App) colsStart(what string) {
	a.mu.Lock()
	a.cols.busy, a.cols.errText, a.cols.notice = what, "", ""
	a.mu.Unlock()
}

// colsDone records the result of one collection action.
func (a *App) colsDone(err error, notice string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cols.busy = ""
	if err != nil {
		a.cols.errText = explain(err)
		a.cols.notice = ""
		return
	}
	a.cols.errText = ""
	if notice != "" {
		a.cols.notice = notice
	}
}
