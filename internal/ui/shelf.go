package ui

import (
	"log"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/laincat/nekophage/internal/core"
	"github.com/laincat/nekophage/internal/reader"
	"github.com/laincat/nekophage/internal/shelf"
)

// rememberChapter writes the reading position the reader just opened, so the
// shelf can offer it again.
func (a *App) rememberChapter(key string) {
	if a.shelf == nil || key == "" {
		return
	}
	a.mu.Lock()
	comic, d := a.detailComic, a.detail
	index, list := a.readerChapter, a.readerList
	if comic.ID == "" {
		a.mu.Unlock()
		return
	}
	previous := a.chapterRecorded
	done := make(chan struct{})
	a.chapterRecorded = done
	a.mu.Unlock()
	chapter := ""
	if index >= 0 && index < len(list) {
		chapter = list[index].Title
	}
	entry := shelf.History{
		Comic: shelf.Comic{Source: key, ID: comic.ID,
			Title:  firstNonEmpty(d.Title, comic.Title),
			Author: firstNonEmpty(d.Subtitle, comic.Subtitle),
			Cover:  firstNonEmpty(d.Cover, comic.Cover)},
		Chapter:      chapter,
		ChapterIndex: index,
		Time:         time.Now().Unix(),
	}
	go func() {
		defer close(done)
		if previous != nil {
			<-previous
		}
		if err := a.shelf.BeginChapter(entry); err != nil {
			log.Printf("nekophage: saving opened chapter: %v", err)
		}
	}()
}

// shelfComic is the shelf's copy of a comic the window is showing.
func shelfComic(key string, comic core.Comic, d core.Details) shelf.Comic {
	return shelf.Comic{Source: key, ID: comic.ID,
		Title:  firstNonEmpty(d.Title, comic.Title),
		Author: firstNonEmpty(d.Subtitle, comic.Subtitle),
		Cover:  firstNonEmpty(d.Cover, comic.Cover)}
}

// progressFromReader writes the reader's position into the shelf. The page
// knows page numbers and percentages; the chapter's name and place in the
// list come from the window, which loaded it.
func (a *App) progressFromReader(p reader.Progress) {
	if a.shelf == nil || p.Comic == "" {
		return
	}
	a.mu.Lock()
	comicID, list, mode, current := a.readerComic, a.readerList, a.mode, a.readerChapter
	key := a.readerSource
	recorded := a.chapterRecorded
	a.mu.Unlock()
	if p.Comic != comicID || p.Source != key {
		return
	}
	// A page that has been replaced still reports where it was; that is not
	// where reading is now.
	if current >= 0 && current < len(list) && list[current].ID != p.Chapter {
		return
	}
	index, title := -1, ""
	if len(list) == 0 && p.Chapter == "" {
		index = 0
	}
	for i, ch := range list {
		if ch.ID == p.Chapter {
			index, title = i, ch.Title
			break
		}
	}
	if index < 0 {
		return
	}
	if recorded != nil {
		<-recorded
	}
	a.mu.Lock()
	stillCurrent := recorded == a.chapterRecorded && p.Comic == a.readerComic && p.Source == a.readerSource && current == a.readerChapter
	a.mu.Unlock()
	if !stillCurrent {
		return
	}
	ok, err := a.shelf.UpdateProgress(p.Source, p.Comic, title, index, p.Page, p.Percent)
	if err != nil {
		log.Printf("nekophage: saving reading position: %v", err)
		return
	}
	// Only the shelf shows the position, so only it needs a redraw.
	if ok && mode == 2 {
		a.win.Update(bump)
	}
}

// switchChapter answers the reader's request for another chapter: it moves
// the window's own idea of the current chapter and returns the address to
// load, which the page then navigates to.
func (a *App) switchChapter(sw reader.Switch) (string, bool) {
	a.mu.Lock()
	comic, list := a.readerComic, a.readerList
	a.mu.Unlock()
	if sw.Comic != comic {
		return "", false
	}
	if len(list) == 0 {
		// A gallery source has one reading unit and names it with an empty
		// chapter id, so there is nothing to look up: reopening the same
		// unit is the only switch there is.
		if sw.Chapter != "" {
			return "", false
		}
		return a.readerURLFor(0), true
	}
	for i, ch := range list {
		if ch.ID != sw.Chapter {
			continue
		}
		a.mu.Lock()
		a.readerChapter = i
		title := a.readerTitle
		a.mu.Unlock()
		title += " · " + ch.Title
		a.readerWin.SetTitle(title)
		a.rememberChapter(sw.Source)
		return a.readerURLFor(i), true
	}
	return "", false
}

// keepPage stores the page the reader kept. The comic and chapter it belongs
// to come from the window, which loaded them.
func (a *App) keepPage(k reader.Keep) bool {
	if a.shelf == nil {
		return false
	}
	a.mu.Lock()
	comic, d := a.detailComic, a.detail
	index, list := a.readerChapter, a.readerList
	a.mu.Unlock()
	if comic.ID == "" || comic.ID != k.Comic {
		return false
	}
	name := ""
	if index >= 0 && index < len(list) && list[index].ID == k.Chapter {
		name = list[index].Title
	}
	err := a.shelf.KeepPage(shelf.ImageFavourite{
		Source:       k.Source,
		ComicID:      k.Comic,
		ComicTitle:   firstNonEmpty(d.Title, comic.Title),
		ChapterID:    k.Chapter,
		ChapterIndex: index,
		ChapterName:  name,
		Page:         k.Page,
		URL:          k.URL,
	})
	if err != nil {
		a.setNotice("收藏本页失败:" + explain(err))
		return false
	}
	a.setNotice("已收藏第 " + itoa(k.Page) + " 页")
	if a.mode == 2 {
		a.win.Update(bump)
	}
	return true
}

// keepComic keeps the open comic in the chosen folder, or takes it out of
// whichever folder holds it.
func (a *App) keepComic() {
	if a.shelf == nil {
		return
	}
	a.mu.Lock()
	key, comic, d, folder := a.currentKey(), a.detailComic, a.detail, a.favFolder
	a.mu.Unlock()
	if comic.ID == "" {
		return
	}
	if heldIn, held := a.shelf.Holds(key, comic.ID); held {
		if err := a.shelf.Remove(heldIn, key, comic.ID); err != nil {
			a.setNotice("取消收藏失败:" + explain(err))
			return
		}
		a.setNotice("已取消收藏")
		a.win.Update(bump)
		return
	}
	if _, err := a.shelf.Move(shelfComic(key, comic, d), folder); err != nil {
		a.setNotice("收藏失败:" + explain(err))
		return
	}
	a.setNotice("已收藏到「" + folder + "」")
	a.saveSettings(key, a.query)
	a.win.Update(bump)
}

// folderNames lists the folders, with the default one always offered.
func (a *App) folderNames() []string {
	names := []string{shelf.DefaultFolder}
	seen := map[string]bool{shelf.DefaultFolder: true}
	if a.shelf == nil {
		return names
	}
	for _, f := range a.shelf.Folders() {
		if !seen[f.Name] {
			seen[f.Name] = true
			names = append(names, f.Name)
		}
	}
	return names
}

// setNotice puts a line under the header and redraws.
func (a *App) setNotice(text string) {
	a.mu.Lock()
	a.setNoticeLocked(text)
	a.mu.Unlock()
	a.win.Update(bump)
}

// setNoticeLocked sets the notice for a caller that already holds a.mu, and does
// not ask the window to redraw: it takes no lock, so holding one is not a way to
// hang the window.
func (a *App) setNoticeLocked(text string) {
	a.notice = text
}

// shelfDemo runs the folder edits a reader would click, for the tools.
func (a *App) shelfDemo() {
	if a.shelf == nil {
		a.setNotice("书架打不开")
		return
	}
	if err := a.shelf.CreateFolder("以后看"); err != nil {
		a.setNotice("新建失败:" + explain(err))
		return
	}
	var moved bool
	for _, f := range a.shelf.Folders() {
		for _, it := range f.Items {
			if _, err := a.shelf.Move(it, "以后看"); err != nil {
				a.setNotice("移动失败:" + explain(err))
				return
			}
			moved = true
			break
		}
		if moved {
			break
		}
	}
	if err := a.shelf.RenameFolder("以后看", "以后再看"); err != nil {
		a.setNotice("重命名失败:" + explain(err))
		return
	}
	a.setNotice("书架编辑自检完成")
	a.win.Update(bump)
}

// shelfView is the reader's own list: what was read, then what was kept.
func (a *App) shelfView(t *ui.Theme) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.shelf == nil {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("书架打不开。").Style(s.TextColor(t.TextMuted))
		})
		return
	}
	history := a.shelf.History(40)
	folders := a.shelf.Folders()
	pictures := a.shelf.Pages(24)

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(history) == 0 && len(folders) == 0 && len(pictures) == 0 {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("书架还是空的").Style(s.TextColor(t.TextMuted))
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("打开的章节会记在这里,详情页可以收藏漫画,阅读器可以收藏单页。").Style(s.FontSize(12), s.TextColor(t.TextMuted))
		})
		return
	}

	ui.ScrollView().Style(s.Grow(1), s.Padding(12, 16)).Children(func() {
		// Adding a folder: the name goes in a field, then a button.
		ui.Row().Style(s.Padding(6, 0), s.Gap(8), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.folderNew in a *ui.Signal and pass it
			inputSig1 := strSignal("field:a.folderNew", func() string { return a.folderNew })
			ui.TextInput(inputSig1).OnChange(func() { a.folderNew = inputSig1.Get() }).Placeholder("新收藏夹的名字").Style(s.Width(180))
			disabled := strings.TrimSpace(a.folderNew) == ""
			// TODO(mygo 1.0): this handler changes a.favFolder, a.folderNew, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button("新建收藏夹").Disabled(disabled).OnClick(func() {
				defer bump()
				if err := a.shelf.CreateFolder(a.folderNew); err != nil {
					a.setNotice("新建失败:" + explain(err))
				} else {
					a.favFolder = strings.TrimSpace(a.folderNew)
					a.setNotice("已新建「" + a.favFolder + "」")
					a.folderNew = ""
				}
				a.win.Update(bump)
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(history) > 0 {
			ui.Text("继续阅读").Style(s.FontSize(14), s.FontWeight(s.Bold), s.Padding(8, 0))
			for _, h := range history {
				a.historyRow(t, h)
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(pictures) > 0 {
			ui.Textf("图片收藏 · %d 张", len(pictures)).Style(s.FontSize(14), s.FontWeight(s.Bold), s.Padding(16, 0, 8, 0))
			for _, p := range pictures {
				a.pictureRow(t, p)
			}
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, f := range folders {
			ui.Row().Style(s.Padding(16, 0, 6, 0), s.Gap(8), s.Align(s.Center)).Children(func() {
				if a.renaming == f.Name {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.renameTo in a *ui.Signal and pass it
					inputSig2 := strSignal("field:a.renameTo", func() string { return a.renameTo })
					ui.TextInput(inputSig2).OnChange(func() { a.renameTo = inputSig2.Get() }).Style(s.Width(180))
					ui.Button("确定").OnClick(func() {
						defer bump()
						if err := a.shelf.RenameFolder(f.Name, a.renameTo); err != nil {
							a.setNotice("重命名失败:" + explain(err))
						} else {
							a.renaming = ""
						}
						a.win.Update(bump)
					})
					ui.Button("取消").OnClick(func() {
						defer bump()
						a.renaming = ""
						a.win.Update(bump)
					})
					return
				}
				ui.Textf("%s · %d 部", f.Name, len(f.Items)).Style(s.FontSize(14), s.FontWeight(s.Bold))
				ui.Spacer()
				// TODO(mygo 1.0): this handler changes a.renaming, a.renameTo, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button("重命名").OnClick(func() {
					defer bump()
					a.renaming, a.renameTo = f.Name, f.Name
					a.win.Update(bump)
				})
				ui.Button("删除").OnClick(func() {
					defer bump()
					if err := a.shelf.DeleteFolder(f.Name); err != nil {
						a.setNotice("删除失败:" + explain(err))
					} else {
						a.setNotice("已删除「" + f.Name + "」")
					}
					a.win.Update(bump)
				})
			})
			if len(f.Items) == 0 {
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("（空）").Style(s.FontSize(12), s.TextColor(t.TextMuted), s.Padding(6, 0))
			}
			for _, it := range f.Items {
				a.favouriteRow(t, f.Name, it)
			}
		}
	})
}

// historyRow is one reading position: cover, title, chapter, when.
func (a *App) historyRow(t *ui.Theme, h shelf.History) {
	name := h.Source + "/" + h.ID
	a.cover(h.Source, h.ID, h.Cover)
	ui.Row().Style(s.Padding(6, 0), s.Gap(10), s.Align(s.Center)).Children(func() {
		a.shelfThumb(t, name)
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(h.Title).Style(s.SingleLine(true))
			line := h.Chapter
			if line == "" {
				line = "第 " + itoa(h.ChapterIndex+1) + " 话"
			}
			if h.Page > 0 {
				line += " · 第 " + itoa(h.Page) + " 页"
			}
			if h.Percent > 0 {
				line += " · " + itoa(h.Percent) + "%"
			}
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%s · %s", line, when(h.Time)).Style(s.FontSize(12), s.TextColor(t.TextMuted), s.SingleLine(true))
		})
		ui.Spacer()
		ui.Button("继续").OnClick(func() {
			defer bump()
			a.resume(h)
		})
		ui.Button("移除").OnClick(func() {
			defer bump()
			if err := a.shelf.ForgetHistory(h.Source, h.ID); err != nil {
				a.setNotice("移除失败:" + explain(err))
				return
			}
			a.win.Update(bump)
		})
	})
}

// favouriteRow is one kept comic.
func (a *App) favouriteRow(t *ui.Theme, folder string, it shelf.Comic) {
	name := it.Source + "/" + it.ID
	a.cover(it.Source, it.ID, it.Cover)
	ui.Row().Style(s.Padding(6, 0), s.Gap(10), s.Align(s.Center)).Children(func() {
		a.shelfThumb(t, name)
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(it.Title).Style(s.SingleLine(true))
			if it.Author != "" {
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(it.Author).Style(s.FontSize(12), s.TextColor(t.TextMuted), s.SingleLine(true))
			}
			// A kept comic may also be a comic being read; the position is
			// what makes "open" useful rather than a fresh start.
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if line := a.positionLine(it.Source, it.ID); line != "" {
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(s.FontSize(12), s.TextColor(t.TextMuted), s.SingleLine(true))
			}
		})
		ui.Spacer()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if names := a.folderNames(); len(names) > 1 {
			// The control shows the folder a row is in until it is moved.
			pick := a.movePick[name]
			if pick == "" {
				pick = folder
			}
			pickSig := strSignal("shelf-move:"+name, func() string { return pick })
			keepSignal(pickSig, func() string { return pick })
			ui.Select(pickSig, names).Style(s.Width(120)).OnChange(func() {
				if _, err := a.shelf.Move(it, pickSig.Get()); err != nil {
					a.setNotice("移动失败:" + explain(err))
				} else {
					a.movePick[name] = pickSig.Get()
				}
				a.win.Update(bump)
			})
		}
		ui.Button("打开").OnClick(func() {
			defer bump()
			a.openShelfComic(it)
		})
		ui.Button("取消收藏").OnClick(func() {
			defer bump()
			if err := a.shelf.Remove(folder, it.Source, it.ID); err != nil {
				a.setNotice("取消收藏失败:" + explain(err))
				return
			}
			a.win.Update(bump)
		})
	})
}

// positionLine describes where reading stopped in one comic, empty when the
// shelf has no position for it.
func (a *App) positionLine(source, id string) string {
	h, ok := a.shelf.HistoryEntry(source, id)
	if !ok {
		return ""
	}
	var parts []string
	if h.Page > 0 {
		parts = append(parts, "第 "+itoa(h.Page)+" 页")
	}
	if h.Percent > 0 {
		parts = append(parts, itoa(h.Percent)+"%")
	}
	if len(parts) == 0 {
		if h.Chapter != "" {
			parts = append(parts, h.Chapter)
		} else {
			parts = append(parts, "第 "+itoa(h.ChapterIndex+1)+" 话")
		}
	}
	return "读到 " + strings.Join(parts, " · ")
}

// pictureRow is one kept page: its thumbnail, where it came from, and a way
// back to it.
func (a *App) pictureRow(t *ui.Theme, p shelf.ImageFavourite) {
	name := pageName(p.Source, p.URL)
	a.pageImage(p.Source, p.ComicID, p.ChapterID, p.URL)
	ui.Row().Style(s.Padding(6, 0), s.Gap(10), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(44), s.Height(60), s.Radius(4), s.Background(t.Surface), s.Overflow(s.Clip)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if b := a.bitmap(name); b != nil {
				ui.Image(func() ui.ImageSource { return b }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			}
		})
		ui.Column().Style(s.Gap(2)).Children(func() {
			title := p.ComicTitle
			if title == "" {
				title = p.ComicID
			}
			ui.Text(title).Style(s.SingleLine(true))
			line := p.ChapterName
			if line == "" {
				line = "第 " + itoa(p.ChapterIndex+1) + " 话"
			}
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%s · 第 %d 页", line, p.Page).Style(s.FontSize(12), s.TextColor(t.TextMuted), s.SingleLine(true))
		})
		ui.Spacer()
		// TODO(mygo 1.0): this handler changes a.resumeChapter, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		ui.Button("回到这一话").OnClick(func() {
			defer bump()
			a.mu.Lock()
			a.resumeChapter = p.ChapterIndex
			a.mu.Unlock()
			a.openShelfComic(shelf.Comic{Source: p.Source, ID: p.ComicID, Title: p.ComicTitle})
		})
		ui.Button("移除").OnClick(func() {
			defer bump()
			if err := a.shelf.ForgetPage(p.Source, p.ComicID, p.URL); err != nil {
				a.setNotice("移除失败:" + explain(err))
				return
			}
			a.win.Update(bump)
		})
	})
}

// shelfThumb draws a cover at list size, or an empty frame while it loads.
func (a *App) shelfThumb(t *ui.Theme, name string) {
	// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Width(44), s.Height(60), s.Radius(4), s.Background(t.Surface), s.Overflow(s.Clip)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if b := a.bitmap(name); b != nil {
			ui.Image(func() ui.ImageSource { return b }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		}
	})
}

// resume reopens the comic of a history entry at the chapter it remembers.
func (a *App) resume(h shelf.History) {
	a.mu.Lock()
	a.resumeChapter = h.ChapterIndex
	a.mu.Unlock()
	a.openShelfComic(shelf.Comic{Source: h.Source, ID: h.ID, Title: h.Title,
		Author: h.Author, Cover: h.Cover})
}

// openShelfComic opens a comic the shelf holds, switching source if needed.
func (a *App) openShelfComic(it shelf.Comic) {
	if it.Source != a.currentKey() {
		a.mu.Lock()
		a.sourceKey = it.Source
		a.results, a.explorePages, a.exploreIndex, a.explorePage = nil, nil, 0, 1
		query := a.query
		a.mu.Unlock()
		a.saveSettings(it.Source, query)
	}
	a.openComic(core.Comic{ID: it.ID, Title: it.Title, Subtitle: it.Author, Cover: it.Cover})
}

// recentSearches shows what was searched before as chips that search again.
// It is only drawn on the empty results screen, so results keep the room.
func (a *App) recentSearches(t *ui.Theme) {
	if a.searches == nil {
		return
	}
	items := a.searches.Items(12)
	if len(items) == 0 {
		return
	}
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("最近搜索").Style(s.FontSize(12), s.TextColor(t.TextMuted))
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, q := range items {
			query := q
			// TODO(mygo 1.0): this handler changes a.query, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(query).OnClick(func() {
				defer bump()
				a.mu.Lock()
				a.query = query
				a.mu.Unlock()
				a.startSearch()
			})
		}
		ui.Button("清空").OnClick(func() {
			defer bump()
			if err := a.searches.Clear(); err != nil {
				a.setNotice("清空失败:" + explain(err))
				return
			}
			a.win.Update(bump)
		})
	})
}

// when renders a timestamp as something short to read.
func when(sec int64) string {
	if sec <= 0 {
		return ""
	}
	d := time.Since(time.Unix(sec, 0))
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return itoa(int(d.Minutes())) + " 分钟前"
	case d < 24*time.Hour:
		return itoa(int(d.Hours())) + " 小时前"
	case d < 30*24*time.Hour:
		return itoa(int(d.Hours()/24)) + " 天前"
	default:
		return time.Unix(sec, 0).Format("2006-01-02")
	}
}
