// Package ui is the app's main window: pick a source, search, open a comic,
// pick a chapter, read it.
//
// The window is native UI drawn by MyGo from Go; the reader opens beside it
// as a window of its own holding a WebView. Work that leaves the machine runs
// on goroutines and reaches the window through Window.Update, so a slow
// request never blocks a frame.
package ui

import (
	"context"
	"fmt"
	"hash/fnv"
	"log"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/laincat/veneracat-core/service"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/laincat/nekophage/internal/collections"
	"github.com/laincat/nekophage/internal/core"
	"github.com/laincat/nekophage/internal/player"
	"github.com/laincat/nekophage/internal/presentation"
	"github.com/laincat/nekophage/internal/profile"
	"github.com/laincat/nekophage/internal/reader"
	"github.com/laincat/nekophage/internal/searches"
	"github.com/laincat/nekophage/internal/shelf"
	"github.com/laincat/veneracat-core/gohost/library"
	"github.com/laincat/veneracat-core/plugin"
)

// TODO(mygo 1.0): ui.GridState is gone: GridView takes items, a key and a cell function; a grid of elements is a Box with s.Columns(…)
// App is the main window's state.
type App struct {
	collectionManager *collections.Manager
	collectionErr     error
	core              *core.Core
	lib               *library.Library
	shelf             *shelf.Shelf
	searches          *searches.Store
	win               *mygo.Window
	scheme            *reader.Server

	mu sync.Mutex

	// sources and the chosen one
	sources   []plugin.Record
	options   []string
	sourceKey string

	// search
	query   string
	results []core.Comic
	// resultSources is the source key of each result when several sources
	// were searched at once; empty when the results are one source's.
	resultSources []string
	searchAll     bool
	page          int
	maxPage       int
	busy          string // what is running: "search", "details", "install"
	errText       string
	notice        string

	// details
	open   bool
	detail core.Details
	// detailCanComment is read once per comic: asking Core inside the render
	// path would run a source call on every repaint.
	detailCanComment bool
	detailComic      core.Comic

	// covers and bitmaps: downloaded bytes and the decoded images the grid
	// draws, bounded by imageCache so a long session does not keep every cover.
	images         imageCache
	imageDownloads imageDownloads

	// browse: mode 0 searches, mode 1 browses a source's explore pages, mode 3
	// browses its category page.
	mode         int
	explorePages []core.ExplorePage
	exploreIndex int
	explore      core.ExploreResult
	explorePage  int
	exploreBusy  bool
	// category: a source's own category page. Each value of each part is its
	// own entry, because that is what the loader takes — a name and the
	// parameter it maps to — not one combination of every part.
	category  core.Category
	catLoaded bool
	catPart   int
	catValue  int
	catPage   int
	catMax    int
	// A ranking page is a second way into a source's comics: one flat option
	// plus paging, loaded by categoryComics.ranking.load.
	catRank       bool
	catRankOption string

	// A source's own favorites, the ones it keeps on the site. The client has a
	// local shelf too; this is a different list, and eleven official sources
	// declare one.
	// jsui is the handler Core asks for source UI; the window shows its spinners.
	jsui *JSHandler

	// The details view keeps the source's own favorites in reach: whether the
	// source supports them, which folders it has, and which of them hold this
	// comic.
	srcFav        core.FavoritesSupport
	srcFavLoaded  bool
	srcFavFolders map[string]string
	srcFavFolder  string
	srcFavHeld    []string
	// srcFavID is the source's own handle for this comic's favorite entry,
	// which some sources need to remove it.
	srcFavID   string
	srcFavBusy bool
	srcFavMsg  string

	favSup          core.FavoritesSupport
	favLoaded       bool
	favFolders      map[string]string
	sourceFavFolder string
	favComics       []core.Comic
	favPage         int
	favMax          int
	favBusy         bool
	favErr          string
	favGen          generation
	catComics       []core.Comic
	catOptions      []string
	catBusy         bool
	catGen          generation

	// chapterQuery filters the chapter list of the open comic.
	chapterQuery string
	// md renders descriptions; one set of options is shared by every view.
	// Links keep markdown's default: http and https open in the browser.
	md markdown.Options

	// reader window
	readerMu        sync.Mutex
	readerWin       *mygo.Window
	readerView      *mygo.WebView
	readerTitle     string
	readerChapter   int
	readerList      []core.Chapter
	readerComic     string
	readerSource    string
	chapterRecorded chan struct{}

	// reqSeq guards against a slow reply replacing a newer screen. Each new
	// search, detail or browse takes a ticket; a reply whose ticket is no
	// longer current is dropped instead of overwriting what the user is
	// looking at now.
	searchGen  generation
	detailGen  generation
	tagGen     generation
	exploreGen generation
	shelfGen   generation

	manageWin  *mygo.Window
	sourceCode *sourceCodePanel
	// comments is the open comment thread, if any.
	comments commentsState
	// logs is the 源日志 panel's window.
	logs logPanel
	// aiWin is the connection to the Magpie installed on this machine.
	aiWin  *mygo.Window
	ai     aiState
	manage manageState
	// svc is the service-plugin panel inside the source manager.
	svc servicePanel
	// cols is the shared-source collection panel beside it.
	cols collectionPanel
	// svcSup runs service methods for the panel, one per window.
	svcSup *service.Supervisor
	// svcSweep stops the goroutine that unloads idle services.
	svcSweep chan struct{}
	// video is the video window and its player.
	video          videoState
	videoSearchGen generation
	// videoPosters remembers which posters were asked for, and videoScroll is
	// the result list's scroll: only the rows in view ask for one.
	videoPosters posterCache
	videoScroll  *ui.ScrollState
	// trailerWin and trailerView are the trailer's own player, and trailerSess
	// its session. The episode keeps the player window and its session.
	trailerMu      sync.Mutex
	trailerWin     *mygo.Window
	trailerView    *mygo.WebView
	trailerSess    *player.Session
	videoDetailGen generation
	videoPlayGen   generation
	videoWin       *mygo.Window
	detailWin      *mygo.Window
	playerWin      *mygo.Window
	playerView     *mygo.WebView
	playerSrv      *player.Server
	playerSess     *player.Session
	novelWin       *mygo.Window
	novels         novelPanel
	// defaultIndexes is the comic subscription address tried first for each
	// track: the main list, the extended list and the MOD list. Each is
	// editable, and the manager remembers what was last filled for it.
	defaultIndexes [laneCount]string
	// defaultVideoIndexURL is the vcvideo.json address tried first in the
	// manager's video subscription row.
	defaultVideoIndexURL string

	// gridIndex is the card chosen in the results grid.
	gridIndex int

	// devExplore picks the browse the tools asked for, once.
	devExploreUsed bool
	devChapterUsed bool
	devAdvanced    bool
	devAutoUsed    bool
	devKept        bool

	// resumeChapter is the chapter a shelf entry asked for, or -1.
	resumeChapter int

	// search filters: the groups the current source offers and the value
	// chosen for each, plus whether the row is open.
	searchGroups []core.SearchOptionGroup
	searchValues []string
	searchKey    string
	filtersOpen  bool

	// shelf editing: which folder to keep into, the name being typed for a
	// new folder, the folder being renamed and its new name, and the folder
	// each row's move control shows.
	favFolder string
	folderNew string
	renaming  string
	renameTo  string
	movePick  map[string]string
	// appearance is the window appearance the user chose, and the writes that
	// save it are waited for before the app leaves.
	appearance       mygo.ThemeSource
	appearanceWrites sync.WaitGroup
	// settingsWin is the app's settings window, made on demand.
	settingsWin *mygo.Window
	// searchFocused is whether the search field has taken the focus once; it is
	// deliberately not reset, so a redraw cannot pull the focus back into it.
	searchFocused bool
	// dev is what the tools that check the interface ask for; the app leaves
	// it empty.
	dev DevOptions
}

// DevOptions drives the window from a tool (cmd/uicheck): search on start,
// and open the first result. Nothing in the app sets it.
type DevOptions struct {
	Query     string
	OpenFirst bool
	// Appearance chooses the window appearance once the window is up, as
	// pressing the control does, so a tool can check that the choice is saved
	// and that the next start uses it.
	Appearance string
	// Novel and VideoWindow open those windows without content, so a tool can
	// photograph their caption and empty state without a book or a source.
	Novel       bool
	VideoWindow bool
	// SettingsPage opens the app's settings window, for a photograph of it.
	SettingsPage bool
	// RetryDetail presses the detail page's 重试 after its first read failed,
	// so the retry is checked against a source rather than assumed.
	RetryDetail bool
	// Zoom lays the window out at 1/Zoom its size and draws it Zoom times
	// larger, the way a desktop at 125% or 150% shows it, so the tools can
	// check text and spacing at those scales without changing this machine's
	// display setting.
	Zoom float32
	// SetSetting changes one declared setting as "key=value" after the panel
	// opens, so the tools can check that a choice is stored.
	SetSetting string
	// OpenSettings opens the sources window with the first source's settings
	// panel, so the tools can capture it.
	OpenSettings bool
	// AI opens the AI window, which talks to the Magpie installed on this
	// machine. AITest also presses 测试连接 and 读取模型, so a capture shows a
	// real catalogue rather than the empty first frame.
	AI     bool
	AITest bool
	// Video searches the video window for this keyword, opens the first
	// result, plays its first episode and reports what the player decoded, so
	// the tools check the whole desktop video path rather than a compile.
	Video string
	// WebSession isolates reader/player storage during development probes.
	// nil keeps the application's normal default session.
	WebSession *mygo.Session
	// VideoOut is where the probe writes the reconstructed frame it read from
	// the player page.
	VideoOut string
	// VideoQuit ends the app once the video probe has reported, so a tool can
	// run it and read the exit code.
	VideoQuit bool
	// VideoListOut is where the video probe writes a capture of the result list,
	// so the posters the rows asked for can be looked at rather than inferred
	// from the requests.
	VideoListOut string
	// PlayerOut is where the video probe writes a capture of the player window,
	// so the scales it is laid out at can be looked at while it holds a player.
	PlayerOut string
	// VideoTrailer plays the source's trailer while the episode runs and
	// checks that the episode's page, media, position, audio and subtitle
	// track did not change.
	VideoTrailer bool
	// VideoRequireSubtitles requires an active cue in a showing text track.
	VideoRequireSubtitles bool
	// VideoSubtitleText also checks the expected language/text, so selecting
	// the wrong subtitle track cannot satisfy the playback probe.
	VideoSubtitleText string
	// VideoRequireAudio requires a positive decoded-audio byte counter after
	// playback, rather than relying on a manifest codec declaration.
	VideoRequireAudio bool
	// VideoForceHLS uses the bundled HLS.js decoder in a playback probe even
	// when the WebView also reports native HLS support.
	VideoForceHLS bool
	// VideoForceNative forces the browser's own HLS decoder, to check the
	// fallback used only where HLS.js cannot run.
	VideoForceNative bool
	// AIPrompt, with -ai, sends this text once the connection and the
	// catalogue are in, so a capture shows a real streamed answer.
	AIPrompt string
	// AIModel fills 默认模型 before a send, since a task needs one.
	AIModel string
	// BackupCookies starts the sources window with the backup import's cookie
	// checkbox ticked, so a capture shows the state the checkbox reports rather
	// than only that it renders.
	BackupCookies bool
	// ComicTracks opens the sources window on up to three subscription
	// addresses (main, extended, MOD) and reads them, so the three-track list
	// can be checked in a real window instead of only in a unit test. The
	// documents are served by the probe.
	ComicTracks []string
	// Category opens the source's category page before capturing, so the
	// tools can show it without a human clicking 分类.
	Category bool
	// Rank picks a ranking option after the category page opens, so a capture
	// shows the ranking list rather than only its buttons.
	Rank string
	// Favorites opens the source's own favorites, so a capture shows what the
	// source answers without a human clicking 源收藏.
	Favorites bool
	// Tag presses one tag on the opened comic, as "namespace|tag". A source decides
	// what a tagged tap means, so this is the only way to photograph that decision:
	// the detail page draws the tag, the press runs comic.onClickTag, and the
	// result is a search or a category page.
	Tag string
	// Callback runs one of the source's own setting callbacks, so a tool can
	// check that the source's UI reaches it at all.
	Callback string
	// Filters opens the source's search filters before capturing.
	Filters bool
	// SearchAll starts with every source selected.
	SearchAll bool
	// KeepPage clicks the reader's 收藏本页 button once.
	KeepPage bool
	// OpenLast opens the last result, which in a merged search belongs to a
	// source other than the chosen one.
	OpenLast bool
	// Filter picks a search filter as "index=key", then searches again, so
	// the tools can check that the choice reaches the source.
	Filter string
	// Shelf opens the shelf instead of searching.
	Shelf bool
	// ScrollPercent scrolls the reader that far into the chapter once it
	// has loaded, so the tools can check the position it reports.
	ScrollPercent int
	// AutoNext turns the reader's automatic next chapter on and scrolls to
	// the end, so the tools can check that it moves on by itself.
	AutoNext bool
	// AdvanceChapter clicks the reader's 下一话 button once, so the tools can
	// check that Go drives the chapter change.
	AdvanceChapter bool
	// ShelfDemo edits folders at startup (create, move, rename) so the tools
	// can check that the shelf's own editing works end to end.
	ShelfDemo bool
	// Favourite keeps the first search result, so the tools can check that
	// the result grid marks what is already on the shelf.
	Favourite bool
	// OpenChapter opens that chapter in the reader once details arrive; -1
	// leaves the reader closed. The tools use it to check the reader path.
	OpenChapter int
	// Browse opens the browse view instead of searching; ExploreIndex and
	// ExplorePage choose which browse and which page of it to load.
	Browse       bool
	ExploreIndex int
	ExplorePage  int

	opened     bool
	favourited bool
}

// The manager's three comic subscription tracks start on the addresses the
// vensrc publication keeps at its latest release: the curated main list, the
// wider extended list and the MOD list it maintains itself. That is a change of
// what a first start opens on: it used to be the project's single combined
// index, and the main track now lists that publication's curated 22 rather than
// the combined list's 96.
//
// A publication that keeps one list still works - fill the main track and leave
// the others empty - and the combined index is still published for anyone who
// wants one list: VeneraCat-Sources/main/compat/comic-index.json can be pasted
// into the main track. Every entry of these lists points at the pinned script
// and states the source's own requirement, which is still enforced.
const (
	defaultMainIndex     = "https://github.com/laincat/vensrc/releases/latest/download/index.json"
	defaultExtendedIndex = "https://github.com/laincat/vensrc/releases/latest/download/extended.json"
	defaultModIndex      = "https://github.com/laincat/vensrc/releases/latest/download/mods.json"
)

// defaultVideoIndex is the video subscription generated from the same
// collection. It is a vcvideo.json document, not a comic index: a comic-only
// client must not read it and a video plugin must not land in the comic list.
const defaultVideoIndex = "https://raw.githubusercontent.com/laincat/VeneraCat-Sources/main/compat/vcvideo.json"

// New builds the app.
// SetJSUI gives the app the source UI handler, so the window can show what a
// source is waiting on.
func (a *App) SetJSUI(h *JSHandler) { a.jsui = h }

func New(c *core.Core, lib *library.Library, srv *reader.Server) *App {
	a := &App{core: c, lib: lib, scheme: srv,
		images:   newImageCache(),
		movePick: map[string]string{}, favFolder: shelf.DefaultFolder,
		// Both mean "no chapter asked for"; zero would open the first one.
		resumeChapter: -1,
		// The manager opens on the three tracks vensrc publishes, so a first
		// start has something to install instead of an empty box. A source
		// whose own minAppVersion is above this client's level stays refused:
		// the index states the requirement, it does not relax it. The video
		// subscription starts on the collection's vcvideo.json for the same
		// reason, in the window's video row.
		defaultIndexes:       [laneCount]string{laneMain: defaultMainIndex, laneExtended: defaultExtendedIndex, laneMod: defaultModIndex},
		defaultVideoIndexURL: defaultVideoIndex}
	a.dev.OpenChapter = -1
	return a
}

// retryDetailForCheck waits for the first read of the opened comic to fail, then
// retries it the way the button does, and reports what the page holds after.
func (a *App) retryDetailForCheck() {
	for i := 0; i < 100; i++ {
		time.Sleep(100 * time.Millisecond)
		a.mu.Lock()
		failed := a.errText != "" && len(a.detail.Chapters) == 0 && a.open
		key, comic := a.currentKey(), a.detailComic
		a.mu.Unlock()
		if !failed {
			continue
		}
		log.Printf("retry: first read failed (%s), retrying through the same entry", a.errText)
		a.reopenComic(key, comic)
		for j := 0; j < 100; j++ {
			time.Sleep(100 * time.Millisecond)
			a.mu.Lock()
			chapters, errText := len(a.detail.Chapters), a.errText
			a.mu.Unlock()
			if chapters > 0 || errText != "" {
				log.Printf("retry: after retry chapters=%d err=%q", chapters, errText)
				return
			}
		}
		log.Printf("retry: nothing came back")
		return
	}
	log.Printf("retry: the first read never failed")
}

// reopenComic asks for the same comic again, which is what a detail page does
// when its first read failed. The empty Details resets the page to its loading
// shape, so the retry is visible while it runs.
func (a *App) reopenComic(key string, comic core.Comic) {
	a.mu.Lock()
	a.detail = core.Details{}
	a.errText = ""
	a.mu.Unlock()
	bump()
	go a.openComicAt(key, comic)
}

// pageTitle names where the window is, for the caption: the comic that is open,
// or the screen.
func (a *App) pageTitle() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.open && a.detailComic.Title != "" {
		return a.detailComic.Title
	}
	switch a.mode {
	case 1:
		return "浏览"
	case 2:
		return "书架"
	case 3:
		return "分类"
	case 4:
		return "源收藏"
	}
	if q := strings.TrimSpace(a.query); q != "" {
		return "搜索：" + q
	}
	return "搜索"
}

// captionContent is what the main window's own title bar says: the app, and
// where in it the user is. The source selector stays in the content, where it
// already works: a control inside a drag region is a hit-testing problem of its
// own, and the caption is not the place to solve it.
func (a *App) captionContent() {
	t := ui.Current().Theme()
	ui.Text("Nekophage").Style(style.FontSize(12), style.FontWeight(style.Medium))
	ui.Text("·").Style(style.FontSize(12), style.TextColor(t.TextMuted))
	ui.Text(a.pageTitle()).Style(style.FontSize(12), style.TextColor(t.TextMuted), style.NoWrap(true))
}

// reportShelfError says the shelf could not be read. It takes the lock for the
// notice alone and lets it go before the window is asked to redraw: setNotice
// takes that lock itself, so holding it here used to hang the window on a start
// that could not read the shelf.
func (a *App) reportShelfError(err error) {
	a.mu.Lock()
	a.setNoticeLocked("读取书架失败:" + explain(err))
	a.mu.Unlock()
	if a.win != nil {
		a.win.Update(bump)
	}
}

// Run shows the window and blocks until the app quits.
func (a *App) Run() error {
	a.collectionManager, a.collectionErr = collections.Open(a.core.DataDir(), core.NewTransport(nil, userAgent, 0))
	if a.collectionManager != nil {
		defer a.collectionManager.Close()
	}
	var shelfErr error
	a.shelf, shelfErr = shelf.Open(a.core.DataDir())
	a.initNovelPanel(shelfErr)
	defer a.novels.writes.Wait()
	defer a.novels.gen.next()
	defer a.appearanceWrites.Wait()
	mygo.App.WhenReady(func() {
		// The appearance is a window setting: it is read and applied before the
		// first window is made, so the window never flashes the other one.
		if prefs, ok := profile.ReadPreferences(a.settingsPath()); ok {
			a.appearance = appearanceSource(prefs.Theme)
		} else {
			a.appearance = appearanceSource("")
		}
		mygo.Theme.SetSource(a.appearance)
		a.win = presentation.NewWindowWithCaption("Nekophage", 1100, 760,
			rerender(a.captionContent), rerender(a.view))
		if shelfErr != nil {
			a.reportShelfError(shelfErr)
		}
		if a.scheme != nil {
			// The reader reports its position, asks for the next chapter and
			// keeps pages; the window answers all three so its own state
			// follows.
			a.scheme.OnProgress(a.progressFromReader)
			a.scheme.OnSwitch(a.switchChapter)
			a.scheme.OnKeep(a.keepPage)
		}
		if st, err := searches.Open(a.core.DataDir()); err != nil {
			log.Printf("nekophage: reading search history: %v", err)
		} else {
			a.searches = st
		}
		a.loadSettings()
		a.refreshSources()
		if a.dev.Appearance != "" {
			a.changeAppearance(appearanceSource(a.dev.Appearance))
		}
		if a.dev.Novel {
			a.openNovel()
		}
		if a.dev.VideoWindow {
			a.openVideo()
		}
		if a.dev.SettingsPage {
			a.openSettings()
		}
		if a.dev.RetryDetail {
			go a.retryDetailForCheck()
		}
		if a.dev.Browse {
			a.setMode(1)
		}
		if a.dev.Shelf {
			a.setMode(2)
		}
		if a.shelf != nil {
			if rows := a.shelf.History(1); len(rows) > 0 {
				go a.prewarmReader()
			}
		}
		if a.dev.SearchAll {
			a.mu.Lock()
			a.searchAll = true
			a.mu.Unlock()
		}
		if a.dev.BackupCookies {
			a.mu.Lock()
			a.manage.backupCookies = true
			a.mu.Unlock()
		}
		if len(a.dev.ComicTracks) > 0 {
			// A probe's addresses take the place of the three defaults, and
			// the window is opened already filled: the read then follows the
			// path the 读取订阅 button takes.
			for i, address := range a.dev.ComicTracks {
				if i < int(laneCount) {
					a.manage.indexTracks[subscriptionLane(i)] = address
				}
			}
			a.manage.tracksSeeded = true
			a.openManage()
			a.loadSubscriptions()
		}
		if a.dev.AI {
			a.openAI()
			// The window reads the stored connection first; connecting before
			// that would race it for the session.
			prompt := a.dev.AIPrompt
			test := a.dev.AITest
			model := a.dev.AIModel
			if test || prompt != "" {
				go func() {
					time.Sleep(600 * time.Millisecond)
					a.aiSaveAndTest()
					if prompt == "" {
						return
					}
					// 测试连接 and 读取模型 run in the background; the send needs
					// a session, so wait for one instead of sending into a nil.
					for i := 0; i < 100; i++ {
						time.Sleep(100 * time.Millisecond)
						a.mu.Lock()
						ready := a.ai.session != nil && !a.ai.running
						a.mu.Unlock()
						if ready {
							break
						}
					}
					a.mu.Lock()
					a.ai.prompt = prompt
					if model != "" {
						a.ai.model = model
					}
					a.mu.Unlock()
					a.aiSend()
				}()
			}
		}
		if a.dev.Video != "" {
			a.runVideoProbe(a.dev.Video, a.dev.VideoOut, a.dev.VideoQuit)
		}
		if a.dev.OpenSettings {
			a.openManage()
			// The panel reads the declaration, which is JS work: show the
			// window first, then ask.
			go func() {
				time.Sleep(500 * time.Millisecond)
				key := a.currentKey()
				a.openSourceSettings(key)
				if spec := a.dev.SetSetting; spec != "" {
					time.Sleep(1500 * time.Millisecond)
					a.devSetSetting(key, spec)
				}
			}()
		}
		if a.dev.Category {
			a.setMode(3)
		}
		if a.dev.Favorites {
			a.setMode(4)
		}
		if dev := a.dev.Tag; dev != "" && a.dev.OpenFirst {
			go func() {
				// The detail page has to have loaded its tags before one can be
				// pressed.
				time.Sleep(5 * time.Second)
				ns, tag, ok := strings.Cut(dev, "|")
				if !ok {
					log.Printf("nekophage: tag %q is not namespace|tag", dev)
					return
				}
				a.tagClicked(ns, tag)
			}()
		}
		if cb := a.dev.Callback; cb != "" {
			go func() {
				// The source must be installed and its declaration read first.
				time.Sleep(3 * time.Second)
				// The same entry the button uses, so a capture shows the panel the
				// user would see: the press state, then what the source answered.
				// Reaching Core directly would prove the source runs and skip the
				// part this tool exists to photograph.
				a.callSettingCallback(a.currentKey(), cb)
			}()
		}
		if rank := a.dev.Rank; rank != "" {
			// The declaration loads as JS work, so give it a moment first.
			go func() {
				time.Sleep(2500 * time.Millisecond)
				a.loadRankingPage(a.currentKey(), rank, 1)
			}()
		}
		if a.dev.Filters {
			a.mu.Lock()
			a.filtersOpen = true
			a.mu.Unlock()
		}
		if a.dev.ShelfDemo {
			a.shelfDemo()
		}
		if q := a.dev.Query; q != "" {
			a.query = q
			// With a filter to apply, the search waits for the filters, so
			// the source is not asked twice.
			if a.dev.Filter == "" {
				a.startSearch()
			}
		}
	})
	return mygo.App.Run()
}

// SetDevOptions drives the window from a tool. It must be called before Run.
func (a *App) SetDevOptions(opts DevOptions) {
	a.dev = opts
}

// Window is the main window, once Run has made it.
func (a *App) Window() *mygo.Window { return a.win }

// ManageWindow is the sources window, for the development tools that capture
// it.
func (a *App) ManageWindow() *mygo.Window { return a.manageWin }

// LogWindow is the source log panel, or nil before it is opened.
func (a *App) LogWindow() *mygo.Window { return a.logs.win }

// AIWindow is the AI window, or nil before it is opened.
func (a *App) AIWindow() *mygo.Window { return a.aiWin }

// --- data ---

// refreshSources reloads the installed list on the window's thread.
func (a *App) refreshSources() {
	a.mu.Lock()
	a.sources = a.lib.ComicSources()
	a.options = make([]string, 0, len(a.sources))
	keep := false
	for _, s := range a.sources {
		label := s.Name
		if !s.Enabled {
			label += "(已停用)"
		}
		a.options = append(a.options, label)
		if s.Key == a.sourceKey {
			keep = true
		}
	}
	if !keep {
		a.sourceKey = ""
		for _, s := range a.sources {
			if s.Enabled {
				a.sourceKey = s.Key
				break
			}
		}
	}
	key := a.sourceKey
	a.mu.Unlock()
	a.refreshNovelSources()
	// The filters belong to the source, so they are read whenever the list of
	// sources changes under them.
	go func() { a.loadSearchOptions(key) }()
}

// sourceName is a source's display name.
func (a *App) sourceName(key string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, s := range a.sources {
		if s.Key == key {
			return s.Name
		}
	}
	return key
}

// currentKey returns the key of the chosen source.
func (a *App) currentKey() string {
	if a.sourceKey != "" {
		return a.sourceKey
	}
	for _, s := range a.sources {
		if s.Enabled {
			return s.Key
		}
	}
	return ""
}

// looksLikeLink reports whether the box holds an address rather than a keyword.
//
// A dot alone is not enough: "12.5" has one, and a version number or a title with
// a dot in it must stay a keyword. The last label has to look like a domain —
// at least two characters and a letter — for the box to be treated as a link.
func looksLikeLink(q string) bool {
	if strings.ContainsAny(q, " 	") || q == "" {
		return false
	}
	if strings.Contains(q, "://") {
		return true
	}
	dot := strings.LastIndex(q, ".")
	if dot < 0 {
		return false
	}
	tail := q[dot+1:]
	if i := strings.IndexAny(tail, "/?#"); i >= 0 {
		tail = tail[:i]
	}
	if len(tail) < 2 {
		return false
	}
	for _, r := range tail {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return true
}

// openPastedLink asks the sources whether the address is one of their comics and,
// when one says yes, opens it.
func (a *App) openPastedLink(q string, ticket int) {
	ctx, cancel := context.WithTimeout(a.searchGen.requestContext(ticket), 60*time.Second)
	defer cancel()
	key, id, err := a.core.OpenLink(ctx, q)
	a.win.Update(func() {
		defer bump()
		a.mu.Lock()
		current := a.searchGen.current(ticket)
		a.mu.Unlock()
		if !current {
			return
		}
		a.mu.Lock()
		a.busy = ""
		if err != nil {
			a.errText = explain(err)
			a.mu.Unlock()
			return
		}
		if key == "" {
			// Nothing claimed it: say so and leave the keyword search to the
			// next press, rather than silently searching for a URL.
			a.notice = "没有源认得这个链接,可以把它当关键词搜索"
			a.mu.Unlock()
			a.win.Update(bump)
			return
		}
		if key != a.currentKey() {
			a.sourceKey = key
		}
		a.query = q
		a.mu.Unlock()
		a.openComic(core.Comic{ID: id})
	})
}

// startSearch searches the current source for the typed query.
func (a *App) startSearch() {
	q := strings.TrimSpace(a.query)
	key := a.currentKey()
	if q == "" || key == "" {
		return
	}
	a.mu.Lock()
	a.closeDetailsLocked()
	a.busy, a.errText, a.page, a.maxPage, a.notice = "search", "", 0, 0, ""
	ticket := a.searchGen.next()
	a.mu.Unlock()
	a.saveSettings(key, q)
	// A pasted address is not a keyword: the source that owns the link can name
	// the comic, and searching for the URL would find nothing.
	if looksLikeLink(q) {
		go a.openPastedLink(q, ticket)
		return
	}
	if a.searches != nil {
		go func() { _ = a.searches.Add(q) }()
	}
	if a.searchAll {
		a.searchEverySource(q, ticket)
		return
	}
	a.searchPage(key, q, 1, ticket)
}

// quietSources says what happened to the sources that contributed nothing, so
// a source that errored is never reported as one that simply had no results.
func quietSources(empty, broken int) string {
	var parts []string
	if empty > 0 {
		parts = append(parts, itoa(empty)+" 个源没有结果")
	}
	if broken > 0 {
		parts = append(parts, itoa(broken)+" 个源出错")
	}
	if len(parts) == 0 {
		return ""
	}
	return ",其中 " + strings.Join(parts, "、")
}

// searchEverySource searches every enabled source at once and shows the
// results in one grid, each card knowing where it came from.
func (a *App) searchEverySource(query string, ticket int) {
	a.mu.Lock()
	sources := append([]plugin.Record(nil), a.sources...)
	a.busy, a.errText, a.notice, a.page, a.maxPage = "search", "", "", 1, 0
	a.results, a.resultSources = nil, nil
	a.open = false
	a.mu.Unlock()

	go func() {
		var enabled []plugin.Record
		for _, s := range sources {
			if s.Enabled {
				enabled = append(enabled, s)
			}
		}
		found := make([][]core.Comic, len(enabled))
		failed := make([]string, len(enabled))
		var wg sync.WaitGroup
		// A few sources at a time: a search should not open ten requests at
		// once, and a slow source must not hold up the others.
		sem := make(chan struct{}, 3)
		for i, s := range enabled {
			wg.Add(1)
			go func(i int, key string) {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(a.searchGen.requestContext(ticket), 60*time.Second)
				defer cancel()
				select {
				case <-ctx.Done():
					return
				case sem <- struct{}{}:
				}
				defer func() { <-sem }()
				if ctx.Err() != nil {
					return
				}
				options, ok := a.optionsFor(key)
				if !ok {
					options, _ = a.core.DefaultOptions(ctx, key)
				}
				page, err := a.core.Search(ctx, key, query, options, 1)
				if err != nil {
					failed[i] = key
					return
				}
				found[i] = page.Comics
			}(i, s.Key)
		}
		wg.Wait()

		a.win.Update(func() {
			defer bump()
			a.mu.Lock()
			defer a.mu.Unlock()
			if !a.searchGen.current(ticket) {
				return
			}
			a.busy = ""
			a.results, a.resultSources = nil, nil
			empty, broken := 0, 0
			for i := range enabled {
				// A source that errored is not a source that found nothing:
				// one says the source is broken, the other says the query is.
				if failed[i] != "" {
					broken++
					continue
				}
				if len(found[i]) == 0 {
					empty++
					continue
				}
				for _, comic := range found[i] {
					a.results = append(a.results, comic)
					a.resultSources = append(a.resultSources, enabled[i].Key)
				}
			}
			a.page, a.maxPage = 1, 0
			if len(a.results) == 0 {
				a.notice = "没有结果" + quietSources(empty, broken)
			} else if tail := quietSources(empty, broken); tail != "" {
				a.notice = itoa(len(a.results)) + " 部" + tail
			}
			if a.dev.OpenLast && !a.dev.opened && len(a.results) > 0 {
				a.dev.opened = true
				last := len(a.results) - 1
				comic, key := a.results[last], a.sourceOf(last)
				go func() { a.openComicAt(key, comic) }()
			} else if a.dev.OpenFirst && !a.dev.opened && len(a.results) > 0 {
				a.dev.opened = true
				first, key := a.results[0], a.resultSources[0]
				go func() { a.openComicAt(key, first) }()
			}
		})
	}()
}

// sourceOf returns the source a result came from.
func (a *App) sourceOf(index int) string {
	if index >= 0 && index < len(a.resultSources) {
		return a.resultSources[index]
	}
	return a.currentKey()
}

// searchTicket is the ticket a pagination request belongs to. A new search has
// already replaced the results, so an old page must not be appended to a list
// it was never part of.
func (a *App) searchTicket() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.searchGen.peek()
}

// searchPage fetches one page of results off the window's thread. ticket names
// the search it belongs to; a reply for an older search is history.
func (a *App) searchPage(key, query string, page, ticket int) {
	go func() {
		ctx, cancel := context.WithTimeout(a.searchGen.requestContext(ticket), 90*time.Second)
		defer cancel()
		// One value per search group: the ones chosen in the filter row, or
		// the source's defaults for a source whose filters have not loaded.
		options, ok := a.optionsFor(key)
		var err error
		if !ok {
			options, err = a.core.DefaultOptions(ctx, key)
		}
		var res core.Page
		if err == nil {
			res, err = a.core.Search(ctx, key, query, options, page)
		}
		a.win.Update(func() {
			defer bump()
			a.mu.Lock()
			defer a.mu.Unlock()
			if !a.searchGen.current(ticket) {
				// A newer search owns the screen; this reply is history.
				return
			}
			a.busy = ""
			if err != nil {
				a.errText = explain(err)
				return
			}
			if page <= 1 {
				a.results = res.Comics
				a.resultSources = nil
			} else {
				seen := map[string]bool{}
				for _, c := range a.results {
					seen[c.ID] = true
				}
				for _, c := range res.Comics {
					if !seen[c.ID] {
						a.results = append(a.results, c)
					}
				}
			}
			a.page = page
			a.maxPage = res.MaxPage
			if len(a.results) == 0 {
				a.notice = "没有结果"
			}
			if a.dev.Favourite && !a.dev.favourited && len(a.results) > 0 {
				a.dev.favourited = true
				first := a.results[0]
				if a.shelf != nil {
					if _, err := a.shelf.Add(shelf.DefaultFolder, shelfComic(key, first, core.Details{})); err != nil {
						a.setNotice(explain(err))
					}
				}
			}
			if a.dev.OpenFirst && !a.dev.opened && len(a.results) > 0 {
				a.dev.opened = true
				first := a.results[0]
				go func() { a.openComic(first) }()
			}
		})
	}()
}

// openComicAt opens a comic that may belong to a source other than the
// chosen one; the window follows the comic's source so the reader and the
// shelf keep recording the right place.
func (a *App) openComicAt(key string, c core.Comic) {
	if key != "" && key != a.currentKey() {
		a.mu.Lock()
		// Keep the merged grid for 返回; retiring the old source's reads
		// must not throw away the results the user just selected from.
		results, sources := a.results, a.resultSources
		a.selectSourceLocked(key)
		a.results, a.resultSources = results, sources
		query := a.query
		a.mu.Unlock()
		a.saveSettings(key, query)
	}
	a.openComic(c)
}

// openComic loads a comic's details.
func (a *App) openComic(c core.Comic) {
	key := a.currentKey()
	a.mu.Lock()
	a.searchGen.next()
	a.cancelBrowseReadsLocked()
	a.open, a.detailComic, a.busy, a.errText, a.notice = true, c, "details", "", ""
	a.detail = core.Details{}
	a.detailCanComment = false
	a.tagGen.next()
	a.srcFavLoaded, a.srcFavFolders, a.srcFavHeld, a.srcFavMsg = false, nil, nil, ""
	ticket := a.detailGen.next()
	a.mu.Unlock()
	a.loadSourceFavorites(key, c.ID, ticket)
	go func() {
		ctx, cancel := context.WithTimeout(a.detailGen.requestContext(ticket), 90*time.Second)
		defer cancel()
		canComment := a.core.CommentsSupported(ctx, key)
		d, err := a.core.Details(ctx, key, c.ID)
		a.win.Update(func() {
			defer bump()
			a.mu.Lock()
			defer a.mu.Unlock()
			if !a.detailGen.current(ticket) {
				return
			}
			a.busy = ""
			if err != nil {
				a.errText = explain(err)
				return
			}
			a.detail, a.detailCanComment = d, canComment
			if n := a.dev.OpenChapter; n >= 0 && !a.devChapterUsed && (n < len(d.Chapters) || len(d.Chapters) == 0 && n == 0) {
				a.devChapterUsed = true
				go func() { a.openReader(n) }()
			} else if n := a.resumeChapter; n >= 0 && n < len(d.Chapters) {
				a.resumeChapter = -1
				go func() { a.openReader(n) }()
			}
		})
	}()
}

// tagOutcome is what a tapped tag turns into: a search to run, or a sentence
// explaining why nothing runs.
//
// Opening a source's category page needs the parameter its own browse entry
// expects, which this view cannot pass yet; saying so beats searching for a
// word the source did not ask for.
func tagOutcome(action core.TagAction, tag string) (query, notice string) {
	switch action.Action {
	case "search":
		if q := strings.TrimSpace(action.Keyword); q != "" {
			return q, ""
		}
		return "", "这个源没有给出「" + tag + "」的搜索词"
	case "category":
		// The source named a category parameter, not a keyword; the category
		// tab can open on it instead of searching for a word it never wanted.
		return "", ""
	}
	return "", "这个源没有说明「" + tag + "」该做什么"
}

// tagClicked asks the source what a tapped tag means.
//
// The meaning belongs to the source: copy_manga turns an author into a search
// for "作者:<name>", manhuagui turns a 类型 into a category parameter, and a
// source that does not handle the namespace throws with its own message. That
// message is shown as it is, because it is the only honest answer.
func (a *App) tagClicked(namespace, tag string) {
	key := a.currentKey()
	a.mu.Lock()
	ticket := a.tagGen.next()
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(a.tagGen.requestContext(ticket), 30*time.Second)
		defer cancel()
		action, err := a.core.ClickTag(ctx, key, namespace, tag)
		a.win.Update(func() {
			defer bump()
			a.mu.Lock()
			current := a.tagGen.current(ticket)
			a.mu.Unlock()
			if !current {
				return
			}
			if err != nil {
				a.mu.Lock()
				a.notice = explain(err)
				a.mu.Unlock()
				return
			}
			if action.Action == "category" {
				// Open the category tab on the value the source pointed at, so a
				// tapped 类型 lands where the source meant instead of searching
				// for a word it never asked for.
				a.openCategoryAt(action.Param)
				return
			}
			query, notice := tagOutcome(action, tag)
			if query != "" {
				a.mu.Lock()
				a.query = query
				a.mu.Unlock()
				a.startSearch()
				return
			}
			a.mu.Lock()
			a.notice = notice
			a.mu.Unlock()
		})
	}()
}

// openCategoryAt switches to the category tab and selects the value whose
// parameter is param. It reports plainly when the source named a parameter this
// client cannot find, rather than silently landing on the first value.
func (a *App) openCategoryAt(param string) {
	a.setMode(3)
	if param == "" {
		return
	}
	go func() {
		// The declaration may still be loading; wait for it rather than racing.
		deadline := time.Now().Add(20 * time.Second)
		for {
			a.mu.Lock()
			loaded := a.catLoaded
			a.mu.Unlock()
			if loaded || time.Now().After(deadline) {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		a.mu.Lock()
		key := a.currentKey()
		cat := a.category
		a.mu.Unlock()
		for part, p := range cat.Parts {
			for value := range p.Categories {
				candidate := p.Categories[value]
				if len(p.Params) == len(p.Categories) {
					candidate = p.Params[value]
				} else if p.GroupParam != "" {
					candidate = p.GroupParam
				}
				if candidate == param {
					a.loadCategoryPage(key, part, value, 1)
					return
				}
			}
		}
		a.mu.Lock()
		a.notice = "这个源把「" + param + "」归到分类页,但当前分类声明里没有这一项"
		a.mu.Unlock()
		a.win.Update(bump)
	}()
}

// openReader opens the reader window on one chapter of the open comic.
func (a *App) openReader(index int) {
	key := a.currentKey()
	a.mu.Lock()
	list := a.detail.Chapters
	comicID := a.detailComic.ID
	title := a.detailComic.Title
	a.readerChapter, a.readerList, a.readerComic = index, list, comicID
	a.readerSource = key
	a.readerTitle = title
	a.mu.Unlock()
	win, err := a.ensureReader()
	if err != nil {
		win.SetTitle("阅读(无法打开阅读视图)")
		win.Show()
		return
	}
	win.Show()
	a.loadChapter(key)
}

// ensureReader creates the reader window and its web view once. A caller may
// run it before the reader is needed, so the first chapter does not wait for
// the WebView to start.
func (a *App) ensureReader() (*mygo.Window, error) {
	a.readerMu.Lock()
	defer a.readerMu.Unlock()
	if a.readerWin != nil {
		// A window the user closed cannot be shown again, and its page went
		// with it. Opening a chapter after that has to make a new one, or the
		// reading window comes back empty and the chapter never appears. The
		// place reading stopped at is not lost with it: the app records the page
		// on the shelf, and the page keeps its own place in the session, which
		// belongs to the app rather than the window.
		if !a.readerWin.IsDestroyed() && (a.readerView == nil || !a.readerView.IsDestroyed()) {
			return a.readerWin, nil
		}
		a.readerWin, a.readerView = nil, nil
	}
	win := presentation.NewWindowHidden("阅读", 820, 900, rerender(a.readerView_))
	view, err := win.NewWebView(mygo.WebViewOptions{
		URL: "about:blank", Page: mygo.PageOptions{Session: a.dev.WebSession},
	})
	a.readerWin, a.readerView = win, view
	if err != nil {
		return win, err
	}
	// The body was built before there was a web view to place, and a 1.0 body
	// runs once: without this the window shows its toolbar and nothing else
	// while the page loads underneath.
	win.Update(bump)
	return win, nil
}

// prewarmReader starts the reader's WebView while the shelf is on screen.
// WebView startup is the largest part of the first chapter opening; doing it
// early moves that cost off the click.
func (a *App) prewarmReader() {
	if _, err := a.ensureReader(); err != nil {
		log.Printf("nekophage: prewarming the reader: %v", err)
	}
}

// loadChapter points the reader at the chapter it should show.
func (a *App) loadChapter(key string) {
	if a.readerView == nil {
		return
	}
	a.mu.Lock()
	index := a.readerChapter
	title := a.readerTitle
	list := a.readerList
	a.mu.Unlock()
	u := a.readerURLFor(index)
	if u == "" {
		return
	}
	if index >= 0 && index < len(list) {
		title += " · " + list[index].Title
	}
	a.rememberChapter(key)
	if err := a.readerView.Page().LoadURL(u); err != nil {
		log.Printf("nekophage: opening the reader: %v (%s)", err, u)
	}
	a.readerWin.SetTitle(title)
	if a.dev.AutoNext && !a.devAutoUsed {
		a.devAutoUsed = true
		go func() {
			page := a.readerView.Page()
			time.Sleep(4 * time.Second)
			_, _ = page.Eval("localStorage.setItem('nkreader.auto','1'); location.reload(); 0")
			time.Sleep(10 * time.Second)
			_, _ = page.Eval("scrollTo(0, document.body.scrollHeight); 0")
			time.Sleep(2 * time.Second)
			_, _ = page.Eval("scrollTo(0, document.body.scrollHeight); 0")

		}()
	}
	if a.dev.KeepPage && !a.devKept {
		a.devKept = true
		go func() {
			time.Sleep(16 * time.Second)
			if _, err := a.readerView.Page().Eval("document.getElementById('keep').click(); 0"); err != nil {
				log.Printf("nekophage: keeping a page: %v", err)
			}

		}()
	}
	if a.dev.AdvanceChapter && !a.devAdvanced {
		a.devAdvanced = true
		go func() {
			time.Sleep(10 * time.Second)
			if _, err := a.readerView.Page().Eval("document.getElementById('next').click(); 0"); err != nil {
				log.Printf("nekophage: asking for the next chapter: %v", err)
			}
		}()
	}
	if pct := a.dev.ScrollPercent; pct > 0 {
		// The chapter grows as its lazy images take their room, so the
		// target moves: scroll a few times, as reading would.
		go func() {
			js := "scrollTo(0, (document.body.scrollHeight - innerHeight) * " +
				itoa(pct) + " / 100); 0"
			for i := 0; i < 4; i++ {
				time.Sleep(3 * time.Second)
				if _, err := a.readerView.Page().Eval(js); err != nil {
					log.Printf("nekophage: scrolling the reader: %v", err)
					return
				}
			}
		}()
	}
}

// readerURLFor is the reader's address for one chapter of the open comic,
// with the chapters on either side so the page can offer them.
func (a *App) readerURLFor(index int) string {
	a.mu.Lock()
	list, comic, base := a.readerList, a.readerComic, a.readerTitle
	a.mu.Unlock()
	key := a.currentKey()
	// Where this chapter was left, so a reader that comes back — after the
	// window was closed, on another machine, or with its storage cleared — opens
	// on the page the shelf shows. Only this chapter's own record counts: the
	// shelf keeps one position per comic, and it is the chapter that was read.
	placeAt := func(index int) reader.Place {
		if h, ok := a.shelfEntry(key, comic); ok && h.ChapterIndex == index {
			return reader.Place{Page: h.Page, Percent: h.Percent}
		}
		return reader.Place{}
	}
	if len(list) == 0 {
		// A source may describe a comic with no chapter list at all: the
		// gallery is the single reading unit and its loadEp takes an empty
		// chapter id. Without this the detail view offers 开始阅读 and the
		// reader then loads nothing, so such a source can never be read.
		if index != 0 {
			return ""
		}
		return reader.ReaderURLAt(key, comic, "", base,
			reader.Neighbour{}, reader.Neighbour{}, placeAt(0))
	}
	if index < 0 || index >= len(list) {
		return ""
	}
	var prev, next reader.Neighbour
	if index > 0 {
		ch := list[index-1]
		prev = reader.Neighbour{ID: ch.ID, Title: ch.Title}
	}
	if index+1 < len(list) {
		ch := list[index+1]
		next = reader.Neighbour{ID: ch.ID, Title: ch.Title}
	}
	title := base + " · " + list[index].Title
	return reader.ReaderURLAt(key, comic, list[index].ID, title, prev, next, placeAt(index))
}

// shelfEntry is the reading position the app recorded for one comic, if there
// is a shelf at all.
func (a *App) shelfEntry(key, comic string) (shelf.History, bool) {
	if a.shelf == nil {
		return shelf.History{}, false
	}
	return a.shelf.HistoryEntry(key, comic)
}

// step moves the reader to the next or previous chapter.
func (a *App) step(delta int) {
	a.mu.Lock()
	next := a.readerChapter + delta
	ok := next >= 0 && next < len(a.readerList)
	a.mu.Unlock()
	if !ok {
		return
	}
	a.mu.Lock()
	a.readerChapter = next
	key := a.currentKey()
	a.mu.Unlock()
	a.loadChapter(key)
}

// --- covers ---

// pageName is the cache key of one kept page's image.
func pageName(source, url string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(url))
	return "page/" + source + "/" + strconv.FormatUint(h.Sum64(), 16)
}

// pageImage fetches one kept page through the source's own rules, so a page
// that needs a Referer or a login still shows.
func (a *App) pageImage(source, comicID, chapterID, url string) {
	name := pageName(source, url)
	a.mu.Lock()
	start := a.images.want(name, url)
	ticket := a.shelfGen.peek()
	a.mu.Unlock()
	if !start {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.shelfGen.requestContext(ticket), 60*time.Second)
		defer cancel()
		data, _, err := a.imageDownloads.do(ctx, func(ctx context.Context) ([]byte, string, error) {
			return a.core.FetchImage(ctx, source, url, comicID, chapterID)
		})
		a.win.Update(func() {
			defer bump()
			a.mu.Lock()
			defer a.mu.Unlock()
			if err == nil && len(data) > 0 {
				a.images.finishCover(name, data)
			} else {
				a.images.finishCover(name, nil)
			}
		})
	}()
}

// cover asks for a cover's bytes once; the view decodes it when it shows.
func (a *App) cover(key, id, url string) {
	name := key + "/" + id
	a.mu.Lock()
	start := a.images.want(name, url)
	ticket := a.coverTicketLocked()
	a.mu.Unlock()
	if !start {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.coverContext(ticket), 30*time.Second)
		defer cancel()
		data, ctype, err := a.imageDownloads.do(ctx, func(ctx context.Context) ([]byte, string, error) {
			return a.core.FetchThumbnail(ctx, key, url, id)
		})
		debugLog("cover %s/%s: %d bytes, %s, err %v", key, id, len(data), ctype, err)
		a.win.Update(func() {
			defer bump()
			a.mu.Lock()
			defer a.mu.Unlock()
			if err == nil {
				a.images.finishCover(name, data)
			} else {
				// Failed: remembered so it is not retried this session.
				a.images.finishCover(name, nil)
			}
		})
	}()
}

// bitmap decodes a cover once, for the image element. A cover that has not
// arrived yet must not be remembered as missing: the frame that first draws
// a card runs before the download finishes, so only decoded bitmaps and
// failed downloads are remembered.
func (a *App) bitmap(name string) ui.ImageSource {
	return a.images.decoded(name)
}

// --- view ---

func (a *App) view() {
	c := ui.Current()
	t := c.Theme()
	if a.dev.Zoom > 0 && a.dev.Zoom != c.Zoom() {
		c.SetZoom(a.dev.Zoom)
	}
	a.mu.Lock()
	sources, options, open, busy, errText, notice := a.sources, a.options, a.open, a.busy, a.errText, a.notice
	results := a.results
	chapters := len(a.detail.Chapters)
	a.mu.Unlock()
	loading := 0
	if a.jsui != nil {
		loading = a.jsui.LoadingCount()
	}

	// The search body draws its own failure and its own empty screen, so the
	// one-line notices above would say the same thing twice. Only the "no
	// results" notice is dropped this way: anything else still belongs in the
	// line, where it is not repeated.
	bodyShowsEmpty := a.mode == 0 && !open && busy == "" && len(results) == 0
	bodyShowsError := bodyShowsEmpty && errText != "" ||
		(open && errText != "" && chapters == 0)
	// A search's "no results" belongs to the results grid: on another screen, or
	// where the grid draws its own empty state, it would describe the wrong
	// thing.
	suppressNotice := strings.HasPrefix(notice, "没有结果") &&
		(bodyShowsEmpty || a.mode != 0 || open)

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		a.header(t, sources, options)

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if errText != "" && !bodyShowsError {
			ui.Text(errText).Style(style.TextColor(style.RGB(224, 49, 49)), style.Padding(12, 16)).Selectable()
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if notice != "" && !suppressNotice {
			ui.Text(notice).Style(style.TextColor(style.Palette.TextMuted), style.Padding(12, 16))
		}
		if loading > 0 {
			// A source asked for a spinner and has not cancelled it: the work is
			// still running somewhere, so say so rather than looking idle.
			ui.Row().Style(style.Padding(8, 16), style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Spinner()
				ui.Text("源正在处理…").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
		}

		if !open && a.mode == 0 && a.filtersOpen {
			a.filtersView(t)
		}

		switch {
		case open:
			a.detailsView(t, busy == "details")
		case a.mode == 1:
			a.browseView(t)
		case a.mode == 2:
			a.shelfView(t)
		case a.mode == 3:
			a.categoryView(t)
		case a.mode == 4:
			a.favoritesView(t)
		default:
			a.resultsView(t, busy == "search")
		}
	})
}

func (a *App) header(t *ui.Theme, sources []plugin.Record, options []string) {
	// The row holds a title, a source select, the mode switch and five
	// buttons: it wraps onto a second line rather than clipping the last one
	// when the window is narrow or the desktop is scaled.
	ui.Row().Style(style.Padding(12, 16), style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
		// With the window's own caption the name is already above the content;
		// without one, the page carries it.
		if ui.Current().TitleBar().Peek().Height == 0 {
			ui.Text("Nekophage").Style(style.FontSize(18), style.FontWeight(style.Bold))
		}
		ui.Spacer()
		// No hint here when there are no sources: the row also holds a fixed-width
		// mode switch, a select and buttons, so a wrapping sentence between them is
		// squeezed to one character per line. The empty state below already says
		// where to add a source.
		if len(sources) > 0 {
			// The list shows each source's name; the index picks its key.
			selSig := strSignal("source", func() string { return "" })
			keepSignal(selSig, func() string { return a.sourceLabel(sources) })
			ui.Select(selSig, options).Style(style.Width(148)).OnChange(func() {
				sel := selSig.Get()
				if i := indexOfOption(options, sel); i >= 0 && i < len(sources) {
					a.mu.Lock()
					a.selectSourceLocked(sources[i].Key)
					a.mu.Unlock()
					if a.mode == 4 {
						a.loadFavorites(a.currentKey())
					}
					if a.mode == 1 {
						a.loadExplorePages()
					}
					if a.mode == 3 {
						a.loadCategoryDecl(a.currentKey())
					}
					a.loadSearchOptions(a.currentKey())
					bump()
				}
			})
		}
		mode := a.mode
		modeSig := a.modeSignal()
		// Every screen the window has is one segment: the two that used to be
		// buttons beside the switch are the same choice, and the row has to fit
		// on one line.
		ui.Segmented(modeSig, "搜索", "浏览", "书架", "分类", "收藏").Style(style.Width(288)).Label("模式").OnChange(func() {
			a.setMode(modeSig.Get())
		})
		if mode == 0 {
			querySig := a.querySignal()
			field := ui.SearchField(querySig).OnChange(func() {
				a.mu.Lock()
				a.query = querySig.Get()
				a.mu.Unlock()
			}).OnSubmit(func() {
				defer bump()
				a.startSearch()
			}).Style(style.Width(190))
			// The field takes the focus when the screen is first shown and there
			// is nothing typed yet: coming back to a half-typed query must not
			// interrupt it, and a redraw must not pull the focus out of whatever
			// else the user is in.
			if !a.searchFocused && strings.TrimSpace(querySig.Peek()) == "" {
				a.searchFocused = true
				field.AutoFocus()
			}

			ui.Button("搜索").OnClick(func() {
				defer bump()
				a.startSearch()
			})
			// TODO(mygo 1.0): this handler changes a.searchAll, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(pickLabel(a.searchAll, "全部源", "当前源")).OnClick(func() {
				defer bump()
				a.mu.Lock()
				a.searchAll = !a.searchAll
				all := a.searchAll
				query := a.query
				a.mu.Unlock()
				if all && strings.TrimSpace(query) != "" {
					a.startSearch()
				}
				a.win.Update(bump)
			})
			if len(a.searchGroups) > 0 {
				// TODO(mygo 1.0): this handler changes a.filtersOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button("筛选").OnClick(func() {
					defer bump()
					a.mu.Lock()
					a.filtersOpen = !a.filtersOpen
					open := a.filtersOpen
					a.mu.Unlock()
					if open {
						// A source's filters are read once; opening the row
						// asks again if the source changed under it.
						if key := a.currentKey(); key != a.searchKey {
							a.loadSearchOptions(key)
						}
					}
					a.win.Update(bump)
				})
			}
		}
		// The three windows that are not a screen of this one live behind one
		// menu, so the row stays a row at 1100 and at a scaled desktop.
		ui.MenuButton("更多", func(m *ui.Menu) {
			m.Item("AI").OnClick(func() { a.openAI(); bump() })
			m.Item("视频").OnClick(func() { a.openVideo(); bump() })
			m.Item("小说").OnClick(func() { a.openNovel(); bump() })
		})
		ui.Button("源管理").OnClick(func() {
			defer bump()
			a.openManage()
		})
		ui.Button("设置").OnClick(func() {
			defer bump()
			a.openSettings()
		})
	})
	ui.Divider()
}

// sourceLabel is the label of the chosen source in options.
func (a *App) sourceLabel(sources []plugin.Record) string {
	for _, s := range sources {
		if s.Key == a.sourceKey {
			if s.Enabled {
				return s.Name
			}
			return s.Name + "(已停用)"
		}
	}
	if len(sources) > 0 {
		return sources[0].Name
	}
	return ""
}

func indexOfOption(options []string, want string) int {
	for i, o := range options {
		if o == want {
			return i
		}
	}
	return -1
}

func (a *App) resultsView(t *ui.Theme, busy bool) {
	a.mu.Lock()
	results := a.results
	page, maxPage := a.page, a.maxPage
	errText := a.errText
	a.mu.Unlock()

	if busy {
		stateSkeletonGrid()
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(results) == 0 {
		// The empty screen and the failure are drawn by the body here, so the
		// one-line notice above does not repeat them (see view). Both offer the
		// same start again, not a second path to it.
		retry := stateAction{Label: "重试", Do: a.startSearch}
		if errText != "" {
			stateError(errText, retry)
			return
		}
		stateEmpty(emptyState{
			Title:   "还没有结果",
			Detail:  "输入关键词搜索,或从“源管理”添加一个漫画源。",
			Actions: []stateAction{retry},
			Extra:   func() { a.recentSearches(t) },
		})
		return
	}

	// Covers are requested as the grid builds their items.
	// Ids are only unique within a source, so a merged grid keys on both.
	key := a.currentKey()
	merged := len(a.resultSources) > 0
	items := make([]resultItem, len(results))
	for i := range results {
		source := key
		if i < len(a.resultSources) {
			source = a.resultSources[i]
		}
		items[i] = resultItem{Comic: results[i], Source: source}
	}
	// The cell has to fit the cover, the title and - in a merged search - the
	// source name. At 240 the name was clipped off below the first row, and a
	// result looked like it had come from nowhere.
	gridSel := strSignal("grid-select", func() string { return "" })
	ui.GridView(items, func(it resultItem) string { return it.Source + "/" + it.Comic.ID }, func(it resultItem, r ui.ListRow) {
		comic, source := it.Comic, it.Source
		// Result cards say when the comic is already on the shelf, so the
		// reader does not look for it twice.
		held := false
		if a.shelf != nil {
			_, held = a.shelf.Holds(source, comic.ID)
		}
		name := source + "/" + comic.ID
		a.cover(source, comic.ID, comic.Cover)
		ui.Column().Style(style.Gap(6)).Children(func() {
			ui.Box().Style(style.Height(180), style.Radius(8), style.Background(t.Surface), style.Overflow(style.Clip)).Children(func() {
				if b := a.bitmap(name); b != nil {
					ui.Image(func() ui.ImageSource { return b }).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
				}
			})
			ui.Text(comic.Title).Style(style.SingleLine(true))
			if comic.Subtitle != "" {
				ui.Text(comic.Subtitle).Style(style.FontSize(11), style.TextColor(t.TextMuted), style.SingleLine(true))
			}
			if merged {
				ui.Text(a.sourceName(source)).Style(style.FontSize(10), style.TextColor(t.TextMuted), style.SingleLine(true))
			}
			if held {
				ui.Text("已在书架").Style(style.FontSize(10), style.TextColor(t.Accent), style.SingleLine(true))
			}
		})
	}).CellSize(150, 260).Select(gridSel).OnActivate(func(it resultItem) {
		a.openComicAt(it.Source, it.Comic)
	}).Style(style.Grow(1), style.Padding(16), style.Gap(16))
	if merged {
		// Several sources at once: each shows its first page, so paging is
		// not offered rather than paging one source of the many.
		return
	}

	ui.Row().Style(style.Padding(10, 16), style.Gap(10), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("第 %d 页", page).Style(style.TextColor(t.TextMuted))
		ui.Spacer()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if page > 1 {
			ui.Button("上一页").OnClick(func() {
				defer bump()
				a.mu.Lock()
				query := a.query
				a.mu.Unlock()
				a.searchPage(key, query, page-1, a.searchTicket())
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if maxPage == 0 || page < maxPage {
			// TODO(mygo 1.0): this handler changes a.busy, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button("下一页").OnClick(func() {
				defer bump()
				a.mu.Lock()
				query := a.query
				a.busy = "search"
				a.mu.Unlock()
				a.searchPage(key, query, page+1, a.searchTicket())
			})
		}
	})
}

// loadCategoryDecl reads the current source's category page and shows its
// first entry. A source without one leaves the mode alone: the button is not
// drawn for it.
func (a *App) loadCategoryDecl(key string) {
	a.mu.Lock()
	a.catBusy, a.errText = true, ""
	ticket := a.catGen.next()
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(a.catGen.requestContext(ticket), 60*time.Second)
		defer cancel()
		cat, err := a.core.CategoryPage(ctx, key)
		a.win.Update(func() {
			defer bump()
			a.mu.Lock()
			if !a.catGen.current(ticket) {
				a.mu.Unlock()
				return
			}
			a.catBusy = false
			if err != nil {
				a.errText = explain(err)
				a.mu.Unlock()
				return
			}
			a.category = cat
			a.catLoaded = true
			a.catPart, a.catValue, a.catPage, a.catMax = 0, 0, 1, 0
			a.catComics = nil
			// The options start from what the source declared, one value per
			// group, exactly like a search's filters.
			a.catOptions = nil
			for _, g := range cat.Options {
				a.catOptions = append(a.catOptions, g.Default)
			}
			a.mu.Unlock()
			if len(cat.Parts) > 0 && len(cat.Parts[0].Categories) > 0 {
				a.loadCategoryPage(key, 0, 0, 1)
			}
		})
	}()
}

// loadCategoryPage loads one entry of the category page.
func (a *App) loadCategoryPage(key string, part, value, page int) {
	a.mu.Lock()
	if part < 0 || part >= len(a.category.Parts) {
		a.mu.Unlock()
		return
	}
	categories := a.category.Parts[part].Categories
	if value < 0 || value >= len(categories) {
		a.mu.Unlock()
		return
	}
	p := a.category.Parts[part]
	// The loader's first argument is the chosen value, not the dimension's
	// name: nhentai looks the value up ("Chinese"), and only the parameter
	// says which group it belongs to.
	name := categories[value]
	param := categories[value]
	// A source may map each value onto its own parameter; a part with a
	// groupParam wants that name instead (nhentai's loader switches on
	// "language"); otherwise the value itself is the parameter.
	if len(p.Params) == len(p.Categories) {
		param = p.Params[value]
	} else if p.GroupParam != "" {
		param = p.GroupParam
	}
	options := a.catOptions
	a.catBusy, a.errText = true, ""
	a.catRank = false
	a.catPart, a.catValue, a.catPage = part, value, page
	ticket := a.catGen.next()
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(a.catGen.requestContext(ticket), 90*time.Second)
		defer cancel()
		res, err := a.core.CategoryComics(ctx, key, name, param, options, page)
		a.win.Update(func() {
			defer bump()
			a.mu.Lock()
			defer a.mu.Unlock()
			if !a.catGen.current(ticket) {
				return
			}
			a.catBusy = false
			if err != nil {
				a.errText = explain(err)
				return
			}
			a.catComics, a.catMax = res.Comics, res.MaxPage
		})
	}()
}

// loadRankingPage reads one page of the source's ranking page, which is a flat
// option list rather than dimensions.
func (a *App) loadRankingPage(key, option string, page int) {
	if key == "" || option == "" {
		return
	}
	a.mu.Lock()
	a.catBusy, a.errText = true, ""
	a.catRank, a.catRankOption, a.catPage, a.catMax = true, option, page, 0
	ticket := a.catGen.next()
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(a.catGen.requestContext(ticket), 90*time.Second)
		defer cancel()
		res, err := a.core.RankingComics(ctx, key, option, page)
		a.win.Update(func() {
			defer bump()
			a.mu.Lock()
			defer a.mu.Unlock()
			if !a.catGen.current(ticket) {
				return
			}
			a.catBusy = false
			if err != nil {
				a.errText = explain(err)
				return
			}
			a.catComics, a.catMax = res.Comics, res.MaxPage
		})
	}()
}

// chooseCatOption changes one of the loader's options and reloads the entry
// that is open, so the choice takes effect the way a search filter does.
func (a *App) chooseCatOption(group int, key string, multi bool) {
	a.mu.Lock()
	if group < len(a.catOptions) {
		if multi {
			current := multiValues(a.catOptions[group])
			out := make([]string, 0, len(current)+1)
			had := false
			for _, v := range current {
				if v == key {
					had = true
					continue
				}
				out = append(out, v)
			}
			if !had {
				out = append(out, key)
			}
			a.catOptions[group] = encodeMulti(out)
		} else {
			a.catOptions[group] = key
		}
	}
	part, value, page := a.catPart, a.catValue, a.catPage
	a.mu.Unlock()
	if a.win != nil {
		a.win.Update(bump)
	}
	a.loadCategoryPage(a.currentKey(), part, value, page)
}

// randomCategory searches for one value of a random part.
//
// The declared randomNumber is not the number of values to join: the source's
// own note says it is "the number of comics to display at the same time", and
// a comic search treats several tags as all-of-them. Joining twenty nhentai
// tags asks for works carrying all twenty, which is nothing: measured on the
// live site, eight tags still answered 20 comics, ten answered none, and twenty
// were rejected outright. One value per click is what the site accepts, and
// clicking again explores another.
func (a *App) randomCategory(part core.CategoryPart) {
	values := append([]string(nil), part.Categories...)
	if len(values) == 0 {
		return
	}
	rand.Shuffle(len(values), func(i, j int) { values[i], values[j] = values[j], values[i] })
	a.mu.Lock()
	a.query = values[0]
	a.mu.Unlock()
	a.setMode(0)
	a.startSearch()
}

// categoryView shows a source's category page: its parts, its options, then the
// comics the chosen entry returned.
func (a *App) categoryView(t *ui.Theme) {
	a.mu.Lock()
	cat, loaded, busy := a.category, a.catLoaded, a.catBusy
	part, value, page, maxPage := a.catPart, a.catValue, a.catPage, a.catMax
	rank, rankOption := a.catRank, a.catRankOption
	comics := a.catComics
	key := a.currentKey()
	a.mu.Unlock()

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !loaded {
		stateSkeletonRows(6)
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(cat.Parts) == 0 {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("这个源没有分类页。").Style(style.TextColor(t.TextMuted))
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if cat.Title != "" {
		ui.Text(cat.Title).Style(style.FontSize(14), style.FontWeight(style.Bold), style.Padding(10, 16))
	}
	// One row per part. Each value is its own entry, not a filter to combine:
	// the loader takes one name and one parameter.
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for i, p := range cat.Parts {
		i, p := i, p
		ui.Row().Style(style.Padding(6, 16), style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(p.Name).Style(style.FontSize(12), style.TextColor(t.TextMuted), style.Width(64))
			if p.Type == "random" {
				// A random part is not loaded: it searches for one of its
				// values, which is what the site accepts (see randomCategory).
				ui.Button("随机一个标签").OnClick(func() {
					defer bump()
					a.randomCategory(p)
				})
				return
			}
			for j, name := range p.Categories {
				j, name := j, name
				if i == part && j == value {
					ui.PrimaryButton(name).OnClick(func() {
						defer bump()
						a.loadCategoryPage(key, i, j, 1)
					})
					continue
				}
				ui.Button(name).OnClick(func() {
					defer bump()
					a.loadCategoryPage(key, i, j, 1)
				})
			}
		})
	}
	// The ranking page, when the source declares one: one flat option, and the
	// same list and pager as a dimension.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if cat.Ranking != nil && len(cat.Ranking.Options) > 0 {
		ui.Row().Style(style.Padding(6, 16), style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("排行").Style(style.FontSize(12), style.TextColor(t.TextMuted), style.Width(64))
			for _, o := range cat.Ranking.Options {
				o := o
				if rank && rankOption == o.Value {
					ui.PrimaryButton(o.Label).OnClick(func() {
						defer bump()
						a.loadRankingPage(key, o.Value, 1)
					})
					continue
				}
				ui.Button(o.Label).OnClick(func() {
					defer bump()
					a.loadRankingPage(key, o.Value, 1)
				})
			}
		})
	}
	// The loader's own options, drawn the way a search's filters are.
	a.mu.Lock()
	groups := append([]core.SearchOptionGroup(nil), cat.Options...)
	values := append([]string(nil), a.catOptions...)
	a.mu.Unlock()
	if len(groups) > 0 {
		optionChips(t, groups, values, a.chooseCatOption)
	}
	ui.Divider()

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if busy {
		stateSkeletonRows(6)
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(comics) == 0 {
		stateEmpty(emptyState{Title: "这个分类没有内容", Detail: "换一个分类或翻回上一页。"})
		return
	}
	ui.ScrollView().Style(style.Grow(1), style.Padding(12, 16)).Children(func() {
		for _, comic := range comics {
			a.browseRow(t, key, comic)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if maxPage > 0 {
			ui.Row().Style(style.Padding(8, 0), style.Gap(10), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("第 %d / %d 页", page, maxPage).Style(style.FontSize(12), style.TextColor(t.TextMuted))
				ui.Spacer()
				if page > 1 {
					ui.Button("上一页").OnClick(func() {
						defer bump()
						if rank {
							a.loadRankingPage(key, rankOption, page-1)
						} else {
							a.loadCategoryPage(key, part, value, page-1)
						}
					})
				}
				if page < maxPage {
					ui.Button("下一页").OnClick(func() {
						defer bump()
						if rank {
							a.loadRankingPage(key, rankOption, page+1)
						} else {
							a.loadCategoryPage(key, part, value, page+1)
						}
					})
				}
			})
		}
	})
}

// coverTicketLocked identifies the view that requested a cover. Callers hold App.mu.
func (a *App) coverTicketLocked() int {
	if a.open {
		return a.detailGen.peek()
	}
	switch a.mode {
	case 1:
		return a.exploreGen.peek()
	case 3:
		return a.catGen.peek()
	default:
		return a.searchGen.peek()
	}
}

func (a *App) coverContext(ticket int) context.Context {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.open {
		return a.detailGen.requestContext(ticket)
	}
	switch a.mode {
	case 1:
		return a.exploreGen.requestContext(ticket)
	case 3:
		return a.catGen.requestContext(ticket)
	default:
		return a.searchGen.requestContext(ticket)
	}
}

// selectSourceLocked retires the old source's reads and cached declarations.
// Both the picker and a result from multi-source search take this path.
func (a *App) selectSourceLocked(key string) {
	a.sourceKey = key
	a.searchGen.next()
	a.exploreGen.next()
	a.catGen.next()
	a.closeDetailsLocked()
	a.busy, a.notice, a.errText = "", "", ""
	a.results, a.resultSources = nil, nil
	a.explorePages, a.exploreIndex, a.explorePage = nil, 0, 1
	a.explore, a.exploreBusy = core.ExploreResult{}, false
	a.category, a.catLoaded, a.catBusy = core.Category{}, false, false
	a.catComics, a.catOptions = nil, nil
	a.favGen.next()
	a.favLoaded, a.favBusy = false, false
	a.favFolders, a.favComics, a.favErr = nil, nil, ""
}

// closeDetailsLocked invalidates all read work for the comic being left.
// Callers hold App.mu; mutations such as adding a source favorite keep their
// own lifecycle and are deliberately not cancelled here.
func (a *App) closeDetailsLocked() {
	a.detailGen.next()
	a.tagGen.next()
	a.open = false
	if a.busy == "details" {
		a.busy = ""
	}
}

func (a *App) closeDetails() {
	a.mu.Lock()
	mode := a.mode
	a.mu.Unlock()
	// Returning to an interrupted browse reloads its declaration if needed.
	a.setMode(mode)
}

// cancelBrowseReadsLocked keeps completed lists but retires any work that would
// otherwise update a detail page or another mode. Interrupted lists reload on
// re-entry instead of keeping an abandoned loading state.
func (a *App) cancelBrowseReadsLocked() {
	a.exploreGen.next()
	if a.exploreBusy {
		a.explorePages = nil
		a.explore = core.ExploreResult{}
	}
	a.exploreBusy = false
	a.catGen.next()
	if a.catBusy {
		a.catLoaded = false
		a.catComics = nil
	}
	a.catBusy = false
}

// setMode switches between searching and browsing.
func (a *App) setMode(mode int) {
	a.mu.Lock()
	if a.mode == 0 && mode != 0 {
		a.searchGen.next()
		if a.busy == "search" {
			a.busy = ""
		}
	}
	if a.mode == 2 && mode != 2 {
		a.shelfGen.next()
	}
	if a.mode != mode && (a.mode == 1 || a.mode == 3) {
		a.cancelBrowseReadsLocked()
	}
	a.closeDetailsLocked()
	a.mode = mode
	need := mode == 1 && len(a.explorePages) == 0
	needCategory := mode == 3 && !a.catLoaded
	needFavorites := mode == 4 && !a.favLoaded
	a.mu.Unlock()
	if need {
		a.loadExplorePages()
	}
	if needCategory {
		a.loadCategoryDecl(a.currentKey())
	}
	if needFavorites {
		a.loadFavorites(a.currentKey())
	}
}

// loadExplorePages lists the current source's browses.
func (a *App) loadExplorePages() {
	key := a.currentKey()
	if key == "" {
		return
	}
	a.mu.Lock()
	a.exploreBusy, a.errText = true, ""
	ticket := a.exploreGen.next()
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(a.exploreGen.requestContext(ticket), 60*time.Second)
		defer cancel()
		pages, err := a.core.ExplorePages(ctx, key)
		a.win.Update(func() {
			defer bump()
			a.mu.Lock()
			if !a.exploreGen.current(ticket) {
				a.mu.Unlock()
				return
			}
			a.exploreBusy = false
			if err != nil {
				a.errText = explain(err)
				a.mu.Unlock()
				return
			}
			a.explorePages = pages
			a.exploreIndex = 0
			a.explore = core.ExploreResult{}
			a.explorePage = 1
			index, page := 0, 1
			if !a.devExploreUsed && (a.dev.ExploreIndex > 0 || a.dev.ExplorePage > 1) {
				index, page = a.dev.ExploreIndex, max(1, a.dev.ExplorePage)
				a.devExploreUsed = true
			}
			a.mu.Unlock()
			// Commit the list before advancing the generation for its first
			// page; Update may schedule this callback asynchronously.
			if len(pages) > 0 {
				a.loadExplore(key, index, page)
			}
		})
	}()
}

// CategoryForCheck reports what the category page is showing: how many parts it
// offers, the first part's name and how many values it lists, and how many comics
// the current choice returned.
//
// The contract has two halves — `category` for the parts and `categoryComics` for
// the options and the loader — so a page can draw its choosers and never load
// anything. Counting comics is how that shows up.
func (a *App) CategoryForCheck() (parts, values, page, comics int, errText string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	parts = len(a.category.Parts)
	if parts > 0 {
		values = len(a.category.Parts[0].Categories)
	}
	page = a.catPage
	comics = len(a.catComics)
	// The category page shares the app's single error line with every other view.
	return parts, values, page, comics, a.errText
}

// DetailForCheck reports what the detail page is showing: the title it loaded and
// how many chapters it lists. A page whose load failed draws an empty list, which
// a capture cannot tell from a comic that genuinely has no chapters.
func (a *App) DetailForCheck() (title string, chapters int, errText string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	title = a.detailComic.Title
	chapters = len(a.detail.Chapters)
	return title, chapters, a.errText
}

// ReaderForCheck is the reader's web view once it exists, so a tool can ask the
// page what it is showing instead of inferring it from a screenshot.
func (a *App) ReaderForCheck() *mygo.WebView {
	a.readerMu.Lock()
	defer a.readerMu.Unlock()
	return a.readerView
}

// SearchForCheck reports what the results grid holds: how many comics the last
// search produced, the title of the first, and the sentence shown when it failed.
// A capture cannot tell a rendered grid from an empty one, so a tool needs the
// numbers the window is actually drawing from.
// QueryForCheck is what the search field holds and what the window is doing,
// so a driver outside the process can tell whether its keys landed.
func (a *App) QueryForCheck() (query, busy string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.query, a.busy
}

func (a *App) SearchForCheck() (count int, firstTitle, errText string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	count = len(a.results)
	if count > 0 {
		firstTitle = a.results[0].Title
	}
	return count, firstTitle, a.errText
}

// BrowseForCheck reports what the browse view is showing: how many sections the
// source declares, how many chips the view draws for them, and how many comics the
// current section holds.
//
// Chips are drawn only when there is more than one section, so this is also how a
// check can tell that rule from a screenshot that merely looks right.
func (a *App) BrowseForCheck() (sections, chips, comics int, errText string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	sections = len(a.explorePages)
	chips = sections
	if sections <= 1 {
		chips = 0
	}
	for _, part := range a.explore.Sections {
		comics += len(part.Comics)
	}
	return sections, chips, comics, a.errText
}

// loadExplore loads one browse page. cursor is the token a browse that pages by
// token handed back last time; "" starts at the beginning.
func (a *App) loadExplore(key string, index, page int) {
	a.loadExploreAt(key, index, page, "")
}

func (a *App) loadExploreAt(key string, index, page int, cursor string) {
	a.mu.Lock()
	a.exploreBusy, a.errText = true, ""
	a.exploreIndex, a.explorePage = index, page
	ticket := a.exploreGen.next()
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(a.exploreGen.requestContext(ticket), 90*time.Second)
		defer cancel()
		res, err := a.core.Explore(ctx, key, index, page, cursor)
		a.win.Update(func() {
			defer bump()
			a.mu.Lock()
			defer a.mu.Unlock()
			if !a.exploreGen.current(ticket) {
				return
			}
			a.exploreBusy = false
			if err != nil {
				a.errText = explain(err)
				return
			}
			a.explore = res
			if len(res.Sections) == 1 && res.Sections[0].Title != "" {
				// A single titled part reads better as its title above the
				// rows, so it stays as it is.
			}
		})
	}()
}

// browseView shows a source's browses: a tab per explore page, then what it
// returned.
func (a *App) browseView(t *ui.Theme) {
	a.mu.Lock()
	pages := a.explorePages
	index, page, busy := a.exploreIndex, a.explorePage, a.exploreBusy
	res := a.explore
	key := a.currentKey()
	a.mu.Unlock()

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if busy && len(pages) == 0 {
		stateSkeletonRows(6)
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(pages) == 0 {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("这个源没有分类浏览。").Style(style.TextColor(t.TextMuted))
		})
		return
	}

	// The tabs of the browses the source offers. A source has a handful of
	// them, so a row is enough and costs less room than a scrolling strip.
	//
	// A source with a single browse gets no row: one chip that is always chosen
	// says nothing, and the iOS client already hides it in that case, so the two
	// clients now read the same way.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(pages) > 1 {
		ui.Row().Style(style.Padding(8, 16), style.Gap(6), style.Align(style.Center)).Children(func() {
			for i, p := range pages {
				label := p.Title
				if label == "" {
					label = "分类 " + itoa(i+1)
				}
				if i == index {
					// The chosen browse reads as the filled one; clicking it
					// loads it again, which is what a reader expects.
					ui.PrimaryButton(label).OnClick(func() {
						defer bump()
						a.loadExplore(key, i, 1)
					})
					continue
				}
				ui.Button(label).OnClick(func() {
					defer bump()
					a.loadExplore(key, i, 1)
				})
			}
		})
		ui.Divider()
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if busy {
		stateSkeletonRows(6)
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(res.Sections) == 0 {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("这个分类没有内容。").Style(style.TextColor(t.TextMuted))
		})
		return
	}

	ui.ScrollView().Style(style.Grow(1), style.Padding(12, 16)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, section := range res.Sections {
			if section.Title != "" {
				ui.Text(section.Title).Style(style.FontSize(14), style.FontWeight(style.Bold), style.Padding(8, 0))
			}
			for _, comic := range section.Comics {
				a.browseRow(t, key, comic)
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if res.MaxPage > 0 || res.Next != "" {
			ui.Row().Style(style.Padding(8, 0), style.Gap(10), style.Align(style.Center)).Children(func() {
				if res.Next != "" {
					// A cursor browse has no page numbers to show; the count of
					// what has been fetched is the honest thing here.
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("第 %d 批", page).Style(style.FontSize(12), style.TextColor(t.TextMuted))
				} else {
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("第 %d / %d 页", page, res.MaxPage).Style(style.FontSize(12), style.TextColor(t.TextMuted))
				}
				ui.Spacer()
				if page > 1 {
					ui.Button("上一页").OnClick(func() {
						defer bump()
						a.loadExplore(key, index, page-1)
					})
				}
				if res.Next != "" {
					ui.Button("下一页").OnClick(func() {
						defer bump()
						a.loadExploreAt(key, index, page+1, res.Next)
					})
				} else if page < res.MaxPage {
					ui.Button("下一页").OnClick(func() {
						defer bump()
						a.loadExplore(key, index, page+1)
					})
				}
			})
		}
	})
}

// browseRow is one comic in a browse list: a small cover, its title, and a
// button that opens it.
func (a *App) browseRow(t *ui.Theme, key string, comic core.Comic) {
	name := key + "/" + comic.ID
	a.cover(key, comic.ID, comic.Cover)
	ui.Row().Style(style.Padding(6, 0), style.Gap(10), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .Background(t.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(44), style.Height(60), style.Radius(4), style.Background(t.Surface), style.Overflow(style.Clip)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if b := a.bitmap(name); b != nil {
				ui.Image(func() ui.ImageSource { return b }).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
			}
		})
		ui.Column().Style(style.Gap(2), style.Grow(1)).Children(func() {
			ui.Text(comic.Title).Style(style.SingleLine(true))
			if comic.Subtitle != "" {
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(comic.Subtitle).Style(style.FontSize(11), style.TextColor(t.TextMuted), style.SingleLine(true))
			}
		})
		ui.Button("打开").OnClick(func() {
			defer bump()
			a.openComic(comic)
		})
	})
}

func itoa(n int) string { return fmt.Sprint(n) }

func (a *App) detailsView(t *ui.Theme, busy bool) {
	a.mu.Lock()
	d, comic, chapters := a.detail, a.detailComic, a.detail.Chapters
	key := a.currentKey()
	sh := a.shelf
	srcFav, srcFavFolders, srcFavHeld := a.srcFav, a.srcFavFolders, a.srcFavHeld
	srcFavFolder, srcFavMsg, srcFavBusy := a.srcFavFolder, a.srcFavMsg, a.srcFavBusy
	canComment := a.detailCanComment
	a.mu.Unlock()

	// The chapter read last, so the list shows where reading stopped even
	// after another chapter was opened and closed.
	var lastChapter shelf.History
	if sh != nil && comic.ID != "" {
		if e, ok := sh.HistoryEntry(key, comic.ID); ok {
			lastChapter = e
		}
	}
	// One row carries the marker: the recorded index while it still names
	// the same chapter, otherwise the first row with that title, since a
	// source may repeat a title across groups.
	markIndex := -1
	if lastChapter.Chapter != "" || lastChapter.Time != 0 {
		if i := lastChapter.ChapterIndex; i >= 0 && i < len(chapters) && chapters[i].Title == lastChapter.Chapter {
			markIndex = i
		} else {
			for i, ch := range chapters {
				if ch.Title == lastChapter.Chapter {
					markIndex = i
					break
				}
			}
		}
	}

	if busy {
		stateSkeletonPanel()
		return
	}

	// A source that failed to open this comic leaves no chapters: say so here,
	// where the way back is, rather than only in the line above.
	a.mu.Lock()
	errText := a.errText
	a.mu.Unlock()
	if errText != "" && len(chapters) == 0 {
		stateError(errText, stateAction{Label: "重试", Do: func() {
			a.reopenComic(key, comic)
		}})
		return
	}

	ui.Row().Style(style.Grow(1), style.Align(style.Start)).Children(func() {
		// Cover and tags.
		ui.Column().Style(style.Width(240), style.Padding(16), style.Gap(10)).Children(func() {
			name := key + "/" + comic.ID
			a.cover(key, comic.ID, firstNonEmpty(d.Cover, comic.Cover))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if b := a.bitmap(name); b != nil {
				ui.Image(func() ui.ImageSource { return b }).Fit(ui.Cover).Style(style.Width(200), style.Height(270), style.Radius(8))
			} else {
				// The cover is a box of its own from the start: a page that
				// jumps when the picture arrives is what this avoids, and a
				// source with no cover gets a drawn one instead of a hole.
				ui.Box().Style(style.Width(200), style.Height(270)).Children(func() {
					stateArtwork(firstNonEmpty(d.Title, comic.Title), 200, 270)
				})
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, g := range d.Tags {
				// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(g.Name).Style(style.FontSize(11), style.TextColor(t.TextMuted))
				// A tag is a way into the source's own search or category
				// page, so each value is a button rather than joined text.
				ui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
					for _, value := range g.Values {
						value, namespace := value, g.Name
						ui.Button(value).OnClick(func() {
							defer bump()
							a.tagClicked(namespace, value)
						})
					}
				})
			}
		})
		ui.Divider()
		// Title, description, chapters.
		ui.Column().Style(style.Grow(1)).Children(func() {
			ui.Column().Style(style.Padding(16), style.Gap(8)).Children(func() {
				ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Text(firstNonEmpty(d.Title, comic.Title)).Style(style.FontSize(20), style.FontWeight(style.Bold))
					ui.Spacer()
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.shelf != nil {
						// The folder to keep this comic in; choosing another
						// one moves a comic that is already kept.
						names := a.folderNames()
						if len(names) > 1 {
							folderSig := strSignal("shelf-folder", func() string {
								a.mu.Lock()
								defer a.mu.Unlock()
								return a.favFolder
							})
							keepSignal(folderSig, func() string {
								if cur := a.favFolder; indexOfOption(names, cur) >= 0 {
									return cur
								}
								return folderSig.Peek()
							})
							ui.Select(folderSig, names).Style(style.Width(130)).OnChange(func() {
								sel := folderSig.Get()
								a.mu.Lock()
								a.favFolder = sel
								query := a.query
								a.mu.Unlock()
								a.saveSettings(key, query)
								if _, held := a.shelf.Holds(key, comic.ID); held {
									if _, err := a.shelf.Move(shelfComic(key, comic, d), sel); err != nil {
										a.setNotice("移动失败:" + explain(err))
									}
									a.win.Update(bump)
								}
							})
						}
						label := "收藏"
						if _, held := a.shelf.Holds(key, comic.ID); held {
							label = "已收藏"
						}
						ui.Button(label).OnClick(func() {
							defer bump()
							a.keepComic()
						})
					}
					// The source's own favorites are a different list from the
					// local shelf, so they get their own control rather than
					// sharing the 收藏 button.
					// The source's own favorites are a different list from the
					// local shelf, so they get their own control rather than
					// sharing the 收藏 button.
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if srcFav.Supported {
						if srcFav.MultiFolder && len(srcFavFolders) > 1 {
							labels, byLabel, labelOf := folderPicker(srcFavFolders)
							pick := labelOf[srcFavFolder]
							if pick == "" && len(labels) > 0 {
								pick = labels[0]
							}
							pickSig := strSignal("srcfav-folder", func() string { return "" })
							keepSignal(pickSig, func() string { return pick })
							ui.Select(pickSig, labels).Style(style.Width(120)).OnChange(func() {
								pick := pickSig.Get()
								a.mu.Lock()
								a.srcFavFolder = byLabel[pick]
								a.mu.Unlock()
								bump()
							})
						}
						label := "收藏到源"
						if len(srcFavHeld) > 0 {
							label = "已在源收藏"
						}
						if srcFavBusy {
							ui.Spinner()
						} else {
							ui.Button(label).OnClick(func() {
								defer bump()
								a.toggleSourceFavorite()
							})
						}
					}
					// A source that keeps comments gets a way in; one that does
					// not keeps the control away instead of showing an empty
					// thread. The flag is read when the comic opens, not here.
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if canComment {
						ui.Button("评论").OnClick(func() {
							defer bump()
							a.openComments()
						})
					}
					ui.Button("返回").OnClick(func() {
						defer bump()
						a.closeDetails()
					})
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if srcFavMsg != "" {
					ui.Text(srcFavMsg).Style(style.FontSize(11)).Selectable()
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if sub := firstNonEmpty(d.Subtitle, comic.Subtitle); sub != "" {
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(sub).Style(style.TextColor(t.TextMuted))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if d.Description != "" {
					// Sources write descriptions in Markdown; a long one
					// scrolls in a box of its own so the chapter list stays
					// in reach.
					ui.ScrollView().Style(style.MaxHeight(240), style.Padding(2)).Children(func() {
						markdown.View(d.Description, &a.md)
					})
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(chapters) == 0 {
					// TODO(mygo 1.0): this handler changes a.detail.Chapters, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					ui.PrimaryButton("开始阅读").OnClick(func() {
						defer bump()
						a.mu.Lock()
						a.detail.Chapters = nil
						a.mu.Unlock()
						a.openReader(0)
					})
				}
			})
			ui.Divider()
			chapterQuerySig := a.chapterQuerySignal()
			ui.Row().Style(style.Padding(6, 12), style.Gap(10), style.Align(style.Center)).Children(func() {
				if len(chapters) == 0 {
					// A gallery source declares no chapter list: the work is
					// the single reading unit, so a chapter count and a
					// chapter filter would both describe nothing.
					ui.Text("整部作品是一个阅读单元").Style(style.FontSize(12), style.TextColor(t.TextMuted))
					return
				}
				ui.DynamicOn(func() string { return chapterQuerySig.Get() }, func(query string) {
					_, matches := filterChapters(chapters, query)
					ui.Textf("共 %d 章", len(chapters)).Style(style.FontSize(12), style.TextColor(t.TextMuted))
					if query != "" {
						ui.Textf("· 找到 %d 章", len(matches)).Style(style.FontSize(12), style.TextColor(t.TextMuted))
					}
					// Where reading stopped, with a way back into it.
					if markIndex >= 0 {
						switch {
						case lastChapter.Page > 0 && lastChapter.Percent > 0:
							ui.Textf("· 上次读到 第 %d 页 · %d%%", lastChapter.Page, lastChapter.Percent).Style(style.FontSize(12), style.TextColor(t.Accent))
						case lastChapter.Page > 0:
							ui.Textf("· 上次读到 第 %d 页", lastChapter.Page).Style(style.FontSize(12), style.TextColor(t.Accent))
						default:
							ui.Text("· 有未读完的记录").Style(style.FontSize(12), style.TextColor(t.Accent))
						}
						ui.Button("继续阅读").OnClick(func() {
							defer bump()
							a.openReader(markIndex)
						})
					}
				})
				ui.SearchField(chapterQuerySig).OnChange(func() {
					a.mu.Lock()
					a.chapterQuery = chapterQuerySig.Get()
					a.mu.Unlock()
				}).Placeholder("筛选章节标题").Label("筛选章节").Style(style.Grow(1))
			})
			if len(chapters) == 0 {
				// The work is one unit and the reader already has a way into
				// it above, so there is no chapter list to draw.
				return
			}
			ui.DynamicOn(func() string { return chapterQuerySig.Get() }, func(query string) {
				shown, matches := filterChapters(chapters, query)
				if len(matches) == 0 {
					ui.Text("没有匹配的章节").Style(style.Padding(12, 16), style.TextColor(t.TextMuted))
					return
				}
				ui.List(shown, func(idx int) int { return idx }, func(idx int, r ui.ListRow) {
					// shown keeps the chapter's index in the whole list, so the
					// reader opens the chapter the row names.
					ch := chapters[idx]
					label := ch.Title
					if ch.Group != "" {
						label = ch.Group + " · " + ch.Title
					}
					ui.Row().Style(style.Padding(6, 16), style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.Text(label).Style(style.Grow(1))
						// Mark where reading stopped.
						if idx == markIndex {
							ui.Text("读到").Style(style.FontSize(11), style.TextColor(t.Accent))
						}
						ui.Button("阅读").OnClick(func() {
							defer bump()
							a.openReader(idx)
						})
					})
				}).Style(style.Grow(1))
			})
		})
	})
}

// readerView_ draws the reader window: chapter controls over the WebView.
func (a *App) readerView_() {
	a.mu.Lock()
	index, list, title := a.readerChapter, a.readerList, a.readerTitle
	a.mu.Unlock()

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Row().Style(style.Padding(8, 12), style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Text(title).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Grow(1))
			prevOK := index > 0
			nextOK := index+1 < len(list)
			ui.Button("上一章").Disabled(!prevOK).OnClick(func() {
				defer bump()
				a.step(-1)
			})
			ui.Button("下一章").Disabled(!nextOK).OnClick(func() {
				defer bump()
				a.step(1)
			})
		})
		ui.Divider()
		// The body runs again when the web view appears (see ensureReader), so
		// this is not a one-shot check of a field that is still nil.
		if a.readerView != nil {
			ui.WebView(a.readerView).Style(style.Grow(1))
		}
	})
}

// filterChapters returns the chapter indices whose title or group matches
// query, and the same as chapters for counting.
func filterChapters(chapters []core.Chapter, query string) ([]int, []core.Chapter) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		all := make([]int, len(chapters))
		for i := range chapters {
			all[i] = i
		}
		return all, chapters
	}
	var idx []int
	var found []core.Chapter
	for i, ch := range chapters {
		if strings.Contains(strings.ToLower(ch.Title), q) || strings.Contains(strings.ToLower(ch.Group), q) {
			idx = append(idx, i)
			found = append(found, ch)
		}
	}
	return idx, found
}

// debugLog prints when NKDEBUG is set, for the tools that check the interface.
func debugLog(format string, args ...any) {
	if os.Getenv("NKDEBUG") == "" {
		return
	}
	fmt.Fprintln(os.Stderr, fmt.Sprintf(format, args...))
}

func (a *App) settingsPath() string { return profile.PreferencesPath(a.core.DataDir()) }

func (a *App) loadSettings() {
	s, ok := profile.ReadPreferences(a.settingsPath())
	if !ok {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if s.Source != "" {
		for _, src := range a.core.Plugins() {
			if src.Key == s.Source {
				a.sourceKey = s.Source
				break
			}
		}
	}
	if a.dev.Query == "" && s.Query != "" {
		a.query = s.Query
	}
	if s.Folder != "" {
		a.favFolder = s.Folder
	}
}

// saveSettings writes the source and query; a failure costs only the
// remembered state, so it is not reported.
func (a *App) saveSettings(source, query string) {
	a.saveSettingsTo(a.settingsPath(), source, query)
}

// saveSettingsTo writes the remembered state to a named file, which the
// tests use. What is there is read first, so the appearance survives.
func (a *App) saveSettingsTo(path, source, query string) {
	a.mu.Lock()
	folder := a.favFolder
	a.mu.Unlock()
	prefs, _ := profile.ReadPreferences(path)
	prefs.Source, prefs.Query, prefs.Folder = source, query, folder
	profile.WritePreferences(path, prefs)
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}
