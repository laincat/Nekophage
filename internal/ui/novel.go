package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/laincat/nekophage/internal/adapt"
	"github.com/laincat/nekophage/internal/core"
	"github.com/laincat/nekophage/internal/novel"
	"github.com/laincat/nekophage/internal/shelf"
	"github.com/laincat/veneracat-core/plugin"
)

type novelScreen int

const (
	novelCatalog novelScreen = iota
	novelBooks
	novelDetails
	novelReading
	novelAdapt
)

// novelPanel belongs to the UI thread. Workers hand results back through post.
// The panel outlives its window so an accepted shelf write can finish on close.
type novelPanel struct {
	core   *core.Core
	shelf  *shelf.Shelf
	post   func(func())
	gen    generation
	writes sync.WaitGroup

	sources        []plugin.Record
	key            string
	query          string
	searched       string
	catalog        *core.NovelPage
	catalogPage    int
	screen         novelScreen
	detailFrom     novelScreen
	book           shelf.Novel
	detail         *core.NovelDetail
	chapter        int
	chapterContent core.NovelChapterContent
	pages          []string
	page           int
	entries        []shelf.NovelEntry
	busy           bool
	err            error
	saving         bool
	shelfErr       error
	adapt          novelAdaptState
	adaptMgrMu     sync.Mutex
	adaptMgr       *adapt.Manager
}

func (a *App) initNovelPanel(shelfErr error) {
	a.novels = novelPanel{core: a.core, shelf: a.shelf, shelfErr: shelfErr, post: a.updateNovel}
	if a.shelf != nil {
		a.novels.entries = a.shelf.Novels()
	}
}

func (a *App) updateNovel(fn func()) {
	a.win.Update(func() {
		defer bump()
		fn()
		if a.novelWin != nil {
			a.novelWin.Update(bump)
		}
	})
}

func (a *App) openNovel() {
	if a.novelWin != nil {
		a.novelWin.Show()
		a.novelWin.Focus()
		return
	}
	p := &a.novels
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: "小说", Width: 860, Height: 720, Content: ui.View(p.view),
	})
	a.novelWin = win
	win.OnClosed(func() {
		a.novelWin = nil
		p.clearRequest()
		p.adapt.reset()
		p.screen, p.key, p.query = novelCatalog, "", ""
		p.catalog, p.detail, p.pages, p.chapterContent = nil, nil, nil, core.NovelChapterContent{}
	})
	a.refreshNovelSources()
	win.Show()
}

func (a *App) refreshNovelSources() {
	if a.novelWin == nil {
		return
	}
	var sources []plugin.Record
	for _, rec := range a.lib.Sources() {
		if rec.Type == plugin.TypeNovelJS && rec.Enabled {
			sources = append(sources, rec)
		}
	}
	a.novels.setSources(sources)
	a.novelWin.Update(bump)
}

func (p *novelPanel) setSources(sources []plugin.Record) {
	p.sources = sources
	changed := !p.hasSource(p.key)
	if changed {
		p.key, p.query, p.catalog = "", "", nil
		if len(sources) > 0 {
			p.key = sources[0].Key
		}
	}
	if p.detail != nil && !p.hasSource(p.book.Source) {
		p.backTo(p.detailFrom)
	} else if changed && p.screen == novelCatalog {
		p.backTo(novelCatalog)
	}
}

func (p *novelPanel) hasSource(key string) bool {
	return slices.ContainsFunc(p.sources, func(rec plugin.Record) bool { return rec.Key == key })
}

func (p *novelPanel) clearRequest() {
	p.gen.next()
	p.busy, p.err = false, nil
}

func (p *novelPanel) backTo(screen novelScreen) {
	p.clearRequest()
	p.adapt.reset()
	p.screen, p.pages, p.chapterContent = screen, nil, core.NovelChapterContent{}
	if screen != novelDetails {
		p.detail = nil
	}
	if screen == novelCatalog && p.catalog == nil && p.key != "" {
		p.loadCatalog("", 1)
	}
}

// request returns an action for the UI thread. A cancelled or replaced
// request cannot publish an error, open a chapter or write reading progress.
func (p *novelPanel) request(work func(context.Context) (func(), error)) {
	ticket := p.gen.next()
	ctx, cancel := context.WithTimeout(p.gen.requestContext(ticket), 90*time.Second)
	p.busy, p.err = true, nil
	go func() {
		defer cancel()
		apply, err := work(ctx)
		if err == nil {
			err = ctx.Err()
		}
		p.post(func() {
			if !p.gen.current(ticket) {
				return
			}
			p.busy, p.err = false, err
			if err == nil {
				apply()
			}
		})
	}()
}

func (p *novelPanel) loadCatalog(query string, number int) {
	key := p.key
	if key == "" {
		return
	}
	query = strings.TrimSpace(query)
	p.request(func(ctx context.Context) (func(), error) {
		var page *core.NovelPage
		var err error
		if query == "" {
			page, err = p.core.NovelPopular(ctx, key, number)
		} else {
			page, err = p.core.NovelSearch(ctx, key, query, number)
		}
		return func() {
			p.catalog, p.searched, p.catalogPage = page, query, number
		}, err
	})
}

func (p *novelPanel) openBook(book shelf.Novel) {
	from := p.screen
	p.request(func(ctx context.Context) (func(), error) {
		detail, err := p.core.NovelDetail(ctx, book.Source, book.ID)
		return func() {
			if !p.hasSource(book.Source) {
				p.err = errors.New("小说源已停用或移除")
				return
			}
			if detail.Title != "" {
				book.Title = detail.Title
			}
			if detail.Author != "" {
				book.Author = detail.Author
			}
			p.book, p.detail, p.detailFrom, p.screen = book, detail, from, novelDetails
		}, err
	})
}

func (p *novelPanel) savedBook() shelf.NovelEntry {
	for _, entry := range p.entries {
		if entry.Source == p.book.Source && entry.ID == p.book.ID {
			return entry
		}
	}
	return shelf.NovelEntry{}
}

func (p *novelPanel) openChapter(index int) {
	if p.detail == nil || index < 0 || index >= len(p.detail.Chapters) || p.saving {
		return
	}
	source, id, chapter := p.book.Source, p.detail.ID, p.detail.Chapters[index]
	p.request(func(ctx context.Context) (func(), error) {
		content, err := p.core.NovelChapter(ctx, source, id, chapter.ID)
		if err != nil {
			return nil, err
		}
		paragraphs, err := novel.Paragraphs(content.HTML)
		if err != nil {
			return nil, err
		}
		pages := novel.Pages(paragraphs)
		if len(pages) == 0 {
			return nil, errors.New("章节没有可阅读的正文")
		}
		return func() {
			page := 0
			if saved := p.savedBook(); saved.ChapterID == chapter.ID {
				page = max(0, min(saved.Page, len(pages)-1))
			}
			p.screen, p.chapter, p.pages, p.chapterContent = novelReading, index, pages, *content
			p.readPage(page)
		}, nil
	})
}

func (p *novelPanel) readPage(page int) {
	if page < 0 || page >= len(p.pages) || p.saving {
		return
	}
	p.page = page
	book, chapterID := p.book, p.detail.Chapters[p.chapter].ID
	p.save(func() error { return p.shelf.RecordNovelProgress(book, chapterID, page) })
}

func (p *novelPanel) keepBook(keep bool) {
	book := p.book
	p.save(func() error { return p.shelf.KeepNovel(book, keep) })
}

func (p *novelPanel) save(write func() error) {
	if p.shelf == nil || p.saving {
		return
	}
	p.saving, p.shelfErr = true, nil
	p.writes.Go(func() {
		err := write()
		entries := p.shelf.Novels()
		p.post(func() { p.saving, p.entries, p.shelfErr = false, entries, err })
	})
}

func (p *novelPanel) view() {
	ui.DynamicOn(func() int { return redraw.Get() }, func(int) { p.viewBody() })
}

func (p *novelPanel) viewBody() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.err != nil {
			ui.Text(p.err.Error()).Style(s.TextColor(s.Palette.Danger)).Selectable()
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.shelfErr != nil {
			ui.Text("小说书架：" + p.shelfErr.Error()).Style(s.TextColor(s.Palette.Danger)).Selectable()
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p.busy || p.saving {
			ui.Spinner()
		}
		switch p.screen {
		case novelCatalog:
			p.catalogView()
		case novelBooks:
			p.booksView()
		case novelDetails:
			p.detailView()
		case novelReading:
			p.readerView()
		case novelAdapt:
			p.adaptView()
		}
	})
}

func (p *novelPanel) catalogView() {
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Button("小说书架").OnClick(func() {
			defer bump()
			p.backTo(novelBooks)
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(p.sources) == 0 {
			ui.Text("请在源管理安装并启用小说源。")
			return
		}
		labels := make([]string, len(p.sources))
		var selected string
		for i, rec := range p.sources {
			labels[i] = rec.Name + " · " + rec.Key
			if rec.Key == p.key {
				selected = labels[i]
			}
		}
		selectedSig := strSignal("novel-source", func() string { return selected })
		keepSignal(selectedSig, func() string { return selected })
		ui.Select(selectedSig, labels).Style(s.Width(205)).Label("小说源").OnChange(func() {
			if index := indexOfOption(labels, selectedSig.Get()); index >= 0 {
				p.key, p.query, p.catalog = p.sources[index].Key, "", nil
				p.loadCatalog("", 1)
				bump()
			}
		})
		querySig := strSignal("novel-query", func() string { return p.query })
		ui.SearchField(querySig).OnChange(func() {
			p.query = querySig.Get()
		}).OnSubmit(func() {
			defer bump()
			p.loadCatalog(p.query, 1)
		}).Style(s.Grow(1))

		ui.Button("搜索").OnClick(func() {
			defer bump()
			p.loadCatalog(p.query, 1)
		})
		// TODO(mygo 1.0): this handler changes p.query, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		ui.Button("热门").OnClick(func() {
			defer bump()
			p.query = ""
			p.loadCatalog("", 1)
		})
	})
	if p.catalog == nil {
		return
	}
	page := p.catalog
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Button("上一页").Disabled(p.busy || p.catalogPage <= 1).OnClick(func() {
			defer bump()
			p.loadCatalog(p.searched, p.catalogPage-1)
		})
		ui.Textf("第 %d 页", p.catalogPage)
		ui.Button("下一页").Disabled(p.busy || p.catalogPage >= page.MaxPage).OnClick(func() {
			defer bump()
			p.loadCatalog(p.searched, p.catalogPage+1)
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(page.Items) == 0 {
		ui.Text("没有找到小说。")
		return
	}
	rows := make([]int, len(page.Items))
	for i := range page.Items {
		rows[i] = i
	}
	ui.List(rows, func(i int) int { return i }, func(i int, r ui.ListRow) {
		item := page.Items[i]
		ui.Button(novelTitle(item.Title, item.Author)).Key(i).Disabled(p.busy).OnClick(func() {
			defer bump()
			p.openBook(shelf.Novel{Source: p.key, ID: item.ID, Title: item.Title, Author: item.Author})
		})
	}).Style(s.Grow(1))
}

func (p *novelPanel) booksView() {
	ui.Button("返回浏览").OnClick(func() {
		defer bump()
		p.backTo(novelCatalog)
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(p.entries) == 0 {
		ui.Text("添加到书架的小说和阅读进度会显示在这里。")
		return
	}
	rows := make([]int, len(p.entries))
	for i := range p.entries {
		rows[i] = i
	}
	ui.List(rows, func(i int) int { return i }, func(i int, r ui.ListRow) {
		entry := p.entries[i]
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			available := p.hasSource(entry.Source)
			ui.Button(novelTitle(entry.Title, entry.Author)).Key(i).Disabled(!available || p.busy).OnClick(func() {
				defer bump()
				p.openBook(entry.Novel)
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if entry.Kept {
				ui.Text("已收藏")
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !available {
				ui.Text("源未启用")
			}
		})
	}).Style(s.Grow(1))
}

func (p *novelPanel) detailView() {
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Button("返回").OnClick(func() {
			defer bump()
			p.backTo(p.detailFrom)
			bump()
		})
		saved := p.savedBook()
		label := "加入书架"
		if saved.Kept {
			label = "取消收藏"
		}
		ui.Button(label).Disabled(p.shelf == nil || p.saving || p.busy).OnClick(func() {
			defer bump()
			p.keepBook(!saved.Kept)
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if index := slices.IndexFunc(p.detail.Chapters, func(ch core.NovelChapter) bool { return ch.ID == saved.ChapterID }); index >= 0 {
			ui.PrimaryButton("继续阅读").Disabled(p.busy || p.saving).OnClick(func() {
				defer bump()
				p.openChapter(index)
			})
		}
	})
	if p.detail == nil { // The back button can clear it in this frame.
		return
	}
	ui.Text(novelTitle(p.book.Title, p.book.Author)).Style(s.FontSize(18), s.FontWeight(s.Bold))
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if p.detail.Summary != "" {
		ui.ScrollView().Style(s.MaxHeight(110)).Children(func() { ui.Text(p.detail.Summary).Selectable() })
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(p.detail.Chapters) == 0 {
		ui.Text("这个来源没有提供章节。")
		return
	}
	rows := make([]int, len(p.detail.Chapters))
	for i := range p.detail.Chapters {
		rows[i] = i
	}
	ui.List(rows, func(i int) int { return i }, func(i int, r ui.ListRow) {
		ui.Button(chapterTitle(p.detail.Chapters[i], i)).Key(i).Disabled(p.saving).OnClick(func() {
			defer bump()
			p.openChapter(i)
		})
	}).Style(s.Grow(1))
}

func (p *novelPanel) readerView() {
	chapter, page := p.chapter, p.page
	detail, pages := p.detail, p.pages
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Button("目录").OnClick(func() {
			defer bump()
			p.backTo(novelDetails)
		})
		ui.Button("上一章").Disabled(p.saving || chapter == 0).OnClick(func() {
			defer bump()
			p.openChapter(chapter - 1)
		})
		ui.Text(chapterTitle(detail.Chapters[chapter], chapter)).Style(s.SingleLine(true), s.Grow(1))
		ui.Button("下一章").Disabled(p.saving || chapter+1 >= len(detail.Chapters)).OnClick(func() {
			defer bump()
			p.openChapter(chapter + 1)
		})
		ui.Button("改编为静态漫画").Disabled(p.busy || p.saving || p.chapterContent.HTML == "").OnClick(func() {
			defer bump()
			p.openAdapt()
		})
	})
	ui.ScrollView().Key(fmt.Sprintf("chapter:%d/page:%d", chapter, page)).Style(s.Grow(1)).Children(func() {
		ui.Text(pages[page]).Style(s.FontSize(18)).Selectable()
	})
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Button("上一页").Disabled(p.busy || p.saving || page == 0).OnClick(func() {
			defer bump()
			p.readPage(page - 1)
		})
		ui.Textf("%d / %d", page+1, len(pages))
		ui.Button("下一页").Disabled(p.busy || p.saving || page+1 >= len(pages)).OnClick(func() {
			defer bump()
			p.readPage(page + 1)
		})
	})
}

func novelTitle(title, author string) string {
	if author == "" {
		return title
	}
	return title + " · " + author
}

func chapterTitle(ch core.NovelChapter, index int) string {
	if ch.Title != "" {
		return ch.Title
	}
	return fmt.Sprintf("第 %d 章", index+1)
}
