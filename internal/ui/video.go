package ui

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/laincat/nekophage/internal/player"
	"github.com/laincat/nekophage/internal/presentation"
	"github.com/laincat/nekophage/internal/shelf"
	"github.com/laincat/veneracat-core/plugin"
	"github.com/laincat/veneracat-core/video"
)

// The video window is the desktop side of Core's video providers. Core parses
// the source and hands back a play declaration; this window only chooses what
// to play and where to resume, and the player window shows it through the
// local media proxy.
type videoState struct {
	// key is the chosen provider; empty means the first enabled one.
	key         string
	query       string
	searchQuery string
	resultsKey  string
	results     []video.Item
	next        string
	busy        string // list search/pagination only
	errText     string
	notice      string
	detailKey   string
	detailBusy  string // details/play resolution only
	detailErr   string
	selected    *video.Item
	details     *video.Details
	line        int
	// playing names the episode in the player window.
	playing  string
	probeErr error
}

// videoSources lists enabled providers. A comic source and a video source can
// share a key, so the list is filtered by type rather than by name.
func (a *App) videoSources() []plugin.Record {
	var out []plugin.Record
	for _, rec := range a.core.Plugins() {
		if rec.Enabled && (rec.Type == plugin.TypeVideoJS || rec.Type == plugin.TypeKazumi || rec.Type == plugin.TypeBuiltin) {
			out = append(out, rec)
		}
	}
	return out
}

// openVideo shows the video window, creating it once.
func (a *App) openVideo() {
	if a.videoWin == nil || a.videoWin.IsDestroyed() {
		window := presentation.NewWindow("视频", 860, 720, rerender(a.videoView))
		a.mu.Lock()
		a.videoWin = window
		a.mu.Unlock()
		window.OnClosed(func() { a.closeVideoList() })
		window.Show()
		return
	}
	a.videoWin.Show()
	a.videoWin.Focus()
}

func (a *App) videoView() {
	a.mu.Lock()
	state := a.video
	sources := a.videoSources()
	a.mu.Unlock()

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Column().Style(style.Padding(16), style.Gap(8)).Children(func() {
			ui.Text("视频").Style(style.FontSize(16), style.FontWeight(style.Bold))
			ui.Text("选择视频源，搜索后打开详情，选择线路和剧集播放。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(sources) == 0 {
				ui.Text("还没有可用的视频源。在「源管理」选择视频源或 Kazumi 规则,从链接或文件安装。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
			labels := make([]string, len(sources))
			for i, s := range sources {
				labels[i] = s.Name
			}
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(sources) > 0 {
					sel := labels[0]
					if state.key != "" {
						for i, s := range sources {
							if s.Key == state.key {
								sel = labels[i]
							}
						}
					}
					selSig := strSignal("video-source", func() string { return sel })
					keepSignal(selSig, func() string { return sel })
					ui.Select(selSig, labels).Style(style.Width(220)).Label("视频源").OnChange(func() {
						if i := indexOfOption(labels, selSig.Get()); i >= 0 {
							a.mu.Lock()
							a.selectVideoSourceLocked(sources[i].Key)
							a.mu.Unlock()
							a.refreshVideoViews()
							a.win.Update(bump)
						}
					})
				}
				videoQuerySig := strSignal("video-query", func() string { return a.video.query })
				ui.SearchField(videoQuerySig).OnChange(func() {
					a.video.query = videoQuerySig.Get()
				}).OnSubmit(func() {
					defer bump()
					a.videoSearch()
				}).Style(style.Width(280))

				ui.Button("搜索").Disabled(len(sources) == 0).OnClick(func() {
					defer bump()
					a.videoSearch()
				})
				ui.Button("更多").Disabled(state.busy != "" || state.next == "").OnClick(func() {
					defer bump()
					a.videoMore()
				})
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.busy != "" {
				ui.Text(state.busy).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.errText != "" {
				ui.Text(state.errText).Style(style.FontSize(12), style.TextColor(style.RGB(224, 49, 49))).Selectable()
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.notice != "" {
				ui.Text(state.notice).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.shelf != nil && len(a.shelf.VideoHistory(5)) > 0 {
				ui.Text("继续观看").Style(style.FontSize(13), style.FontWeight(style.Bold))
				for _, entry := range a.shelf.VideoHistory(5) {
					entry := entry
					label := entry.Title
					if entry.EpisodeName != "" {
						label += " · " + entry.EpisodeName
					}
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.Button(label).OnClick(func() {
							defer bump()
							a.videoResume(entry)
						})
						ui.Text(progressText(entry.Position, entry.Duration)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					})
				}
			}
		})
		ui.Divider()
		scroll := a.videoListScroll()
		ui.ScrollView().Style(style.Grow(1), style.Padding(12, 16)).TrackScroll(scroll).Children(func() {
			// The rows follow the scroll, so a long list asks for the posters of
			// the rows in view and not for every one at once. Both numbers are
			// read inside the binding: taken outside, they would be the ones the
			// window opened with.
			ui.DynamicOn(func() videoWindow {
				return videoWindow{offset: scroll.Y(), max: scroll.MaxY()}
			}, func(window videoWindow) {
				a.videoRows(state, window)
			})
		})
	})
}

// videoWindow is how far the result list is scrolled and how much of it is out
// of view.
type videoWindow struct {
	offset float32
	max    float32
}

// videoListScroll is the result list's scroll state, made once so a rebuild of
// the window keeps reading the same offset.
func (a *App) videoListScroll() *ui.ScrollState {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.videoScroll == nil {
		a.videoScroll = ui.NewScrollState()
	}
	return a.videoScroll
}

// videoRows draws the result list: a poster and its lines per row, and the
// trailer where the source declared one. A poster is asked for only when its
// row is in view.
func (a *App) videoRows(state videoState, window videoWindow) {
	if len(state.results) == 0 {
		if state.busy == "" && state.errText == "" {
			ui.Text("搜索结果会显示在这里。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		}
		return
	}
	// The list is rows of one height, so its content height is known: what the
	// maximum scroll leaves over is the window the rows are seen through.
	content := float64(len(state.results) * videoRowHeight)
	viewport := content - float64(window.max)
	for i, item := range state.results {
		i, item := i, item
		poster := videoPoster(item)
		name := ""
		if poster != "" {
			name = videoArtName(state.resultsKey, poster)
			if posterWanted(float64(window.offset), viewport, i, len(state.results)) && a.videoPosters.claim(poster) {
				a.videoArt(state.resultsKey, poster)
			}
		}
		ui.Row().Style(style.Gap(10), style.Height(videoRowHeight), style.Align(style.Center)).Children(func() {
			a.videoThumb(name)
			ui.Column().Style(style.Gap(2), style.Grow(1)).Children(func() {
				ui.Button(item.Title).OnClick(func() {
					defer bump()
					a.openVideoDetails(item)
				})
				if item.Subtitle != "" {
					ui.Text(item.Subtitle).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
				}
			})
			if videoTrailer(item) != nil {
				ui.Button("预告片").OnClick(func() {
					defer bump()
					a.playTrailer(item)
				})
			}
		})
	}
}

// videoThumb draws one row's poster, or the frame it will take. A poster that
// has not arrived keeps its frame: the list must not jump when it does.
func (a *App) videoThumb(name string) {
	ui.Box().Style(style.Width(64), style.Height(80), style.Radius(4),
		style.Background(style.Palette.SurfacePressed), style.Overflow(style.Clip)).Children(func() {
		if name == "" {
			return
		}
		if b := a.bitmap(name); b != nil {
			ui.Image(func() ui.ImageSource { return b }).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
		}
	})
}

// videoArt asks for one poster's bytes once, through the source's own media
// path: a poster is media like the episode, with the same cookies and referer.
func (a *App) videoArt(key, rawURL string) {
	name := videoArtName(key, rawURL)
	a.mu.Lock()
	start := a.images.want(name, rawURL)
	ticket := a.videoSearchGen.peek()
	a.mu.Unlock()
	if !start {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.videoSearchGen.requestContext(ticket), 30*time.Second)
		defer cancel()
		resp, err := a.core.OpenVideoMedia(ctx, key, rawURL, nil)
		var data []byte
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				data, err = io.ReadAll(io.LimitReader(resp.Body, 4<<20))
			} else {
				err = fmt.Errorf("poster: HTTP %d", resp.StatusCode)
			}
		}
		if err != nil {
			debugLog("video poster %s: %v", rawURL, err)
			data = nil
		}
		a.dispatchVideo(func() {
			defer bump()
			a.mu.Lock()
			a.images.finishCover(name, data)
			a.mu.Unlock()
			a.refreshVideoViews()
		})
	}()
}

// playTrailer shows the trailer a source declares beside the episode. It is a
// second player session in a window of its own, and a quiet one: the episode
// keeps its page, position, audio and subtitles, and the trailer keeps none.
func (a *App) playTrailer(item video.Item) {
	play := videoTrailer(item)
	if play == nil {
		a.mu.Lock()
		a.video.notice = "这个视频没有声明可播放的预告片"
		a.mu.Unlock()
		a.refreshVideoViews()
		return
	}
	server, err := a.playerServer()
	if err != nil {
		a.mu.Lock()
		a.video.notice = "预告片打不开:" + explain(err)
		a.mu.Unlock()
		a.refreshVideoViews()
		return
	}
	key := a.videoKey()
	session, err := server.Open(a.core, key, play, player.Meta{Source: key, ItemID: item.ID, Title: item.Title})
	if err != nil {
		a.mu.Lock()
		a.video.notice = "预告片打不开:" + explain(err)
		a.mu.Unlock()
		a.refreshVideoViews()
		return
	}
	session.Quiet()
	// The window is made outside the app lock: its body is drawn on the main
	// thread, which reads the same lock while this goroutine waits for the
	// window to exist.
	a.trailerMu.Lock()
	a.mu.Lock()
	haveWindow := a.trailerWin != nil && !a.trailerWin.IsDestroyed()
	a.mu.Unlock()
	if !haveWindow {
		win := presentation.NewWindow("预告片", 900, 560, rerender(a.trailerView_))
		view, err := win.NewWebView(mygo.WebViewOptions{
			URL: "about:blank", Page: mygo.PageOptions{Session: a.dev.WebSession},
		})
		if err != nil {
			a.trailerMu.Unlock()
			session.Close()
			a.mu.Lock()
			a.video.notice = "预告片打不开:" + explain(err)
			a.mu.Unlock()
			a.refreshVideoViews()
			return
		}
		win.OnClosed(func() {
			a.mu.Lock()
			if a.trailerSess != nil {
				a.trailerSess.Close()
				a.trailerSess = nil
			}
			a.trailerWin, a.trailerView = nil, nil
			a.mu.Unlock()
		})
		a.mu.Lock()
		a.trailerWin, a.trailerView = win, view
		old := a.trailerSess
		a.trailerSess = session
		a.mu.Unlock()
		a.trailerMu.Unlock()
		if old != nil {
			old.Close()
		}
	} else {
		a.mu.Lock()
		old := a.trailerSess
		a.trailerSess = session
		a.mu.Unlock()
		a.trailerMu.Unlock()
		if old != nil {
			old.Close()
		}
	}
	a.mu.Lock()
	win, view := a.trailerWin, a.trailerView
	a.mu.Unlock()
	title := item.Title + " · 预告片"
	win.SetTitle(title)
	win.Show()
	win.Focus()
	// The body was built before there was a web view to place, and a 1.0 body
	// runs once: without this the window shows an empty frame while the trailer
	// loads underneath, and a page that is never placed fetches nothing.
	win.Update(bump)
	debugLog("video: opening the trailer at %s", session.URL(title, 0))
	if err := view.Page().LoadURL(session.URL(title, 0)); err != nil {
		debugLog("video: opening the trailer: %v", err)
	}
}

// trailerView_ is the trailer window: its own page, nothing else.
func (a *App) trailerView_() {
	a.mu.Lock()
	view := a.trailerView
	a.mu.Unlock()
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		if view != nil {
			ui.WebView(view).Style(style.Grow(1))
		}
	})
}

// progressText is the "watched minutes / total" line under a resume entry.
func progressText(position, duration float64) string {
	if duration <= 0 {
		return ""
	}
	pct := int(position / duration * 100)
	return clockText(position) + " / " + clockText(duration) + " · " + strconv.Itoa(pct) + "%"
}

func clockText(seconds float64) string {
	total := int(seconds)
	if total < 0 {
		total = 0
	}
	h, m, s := total/3600, total%3600/60, total%60
	if h > 0 {
		return strconv.Itoa(h) + ":" + twoDigits(m) + ":" + twoDigits(s)
	}
	return strconv.Itoa(m) + ":" + twoDigits(s)
}

func twoDigits(v int) string {
	if v < 10 {
		return "0" + strconv.Itoa(v)
	}
	return strconv.Itoa(v)
}

func (a *App) videoDetailView() {
	a.mu.Lock()
	state := a.video
	a.mu.Unlock()
	item, details := state.selected, state.details

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Column().Style(style.Padding(16), style.Gap(8)).Children(func() {
			title := "视频详情"
			if item != nil {
				title = item.Title
			}
			ui.Text(title).Style(style.FontSize(16), style.FontWeight(style.Bold))
			// The poster and the trailer belong to the item, so they are here
			// rather than in the list: a row scrolled past must not start a
			// second player.
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if item != nil {
				if poster := videoPoster(*item); poster != "" {
					name := videoArtName(state.detailKey, poster)
					if a.videoPosters.claim(poster) {
						a.videoArt(state.detailKey, poster)
					}
					a.videoThumb(name)
				}
				if videoTrailer(*item) != nil {
					ui.Button("预告片").OnClick(func() {
						defer bump()
						a.playTrailer(*item)
					})
				}
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if details != nil && details.Description != "" {
				ui.Text(details.Description).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.MaxLines(3))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.detailBusy != "" {
				ui.Text(state.detailBusy).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if state.detailErr != "" {
				ui.Text(state.detailErr).Style(style.FontSize(12), style.TextColor(style.RGB(224, 49, 49))).Selectable()
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if details == nil || len(details.Lines) == 0 {
				if state.detailBusy == "" && state.detailErr == "" {
					ui.Text("这个视频没有可播放的线路。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				}
				return
			}
			lines := details.Lines
			names := make([]string, len(lines))
			for i, line := range lines {
				names[i] = line.Name
				if names[i] == "" {
					names[i] = "线路 " + strconv.Itoa(i+1)
				}
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(names) > 1 {
				sel := names[0]
				if state.line >= 0 && state.line < len(names) {
					sel = names[state.line]
				}
				lineSig := strSignal("video-line", func() string { return sel })
				keepSignal(lineSig, func() string { return sel })
				ui.Select(lineSig, names).Style(style.Width(220)).Label("线路").OnChange(func() {
					if index := indexOfOption(names, lineSig.Get()); index >= 0 {
						a.mu.Lock()
						a.videoPlayGen.next()
						a.video.line, a.video.detailBusy = index, ""
						a.mu.Unlock()
						a.detailWin.Update(bump)
					}
				})
			}
		})
		ui.Divider()
		ui.ScrollView().Style(style.Grow(1), style.Padding(12, 16)).Children(func() {
			if details == nil || len(details.Lines) == 0 {
				return
			}
			line := details.Lines[clampIndex(state.line, len(details.Lines))]
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, episode := range line.Episodes {
				i, episode := i, episode
				name := episode.Title
				if name == "" {
					name = "第 " + strconv.Itoa(i+1) + " 集"
				}
				// The saved position is shown next to the episode, so a
				// resumed episode reads as resumed before it is clicked.
				label := name
				if item != nil && a.shelf != nil {
					if saved, ok := a.shelf.VideoProgress(state.detailKey, item.ID, episode.ID); ok && saved.Position > 0 {
						label += "  · " + clockText(saved.Position)
					}
				}
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Button(label).OnClick(func() {
						defer bump()
						a.playVideo(i)
					})
				})
			}
		})
	})
}

func clampIndex(index, length int) int {
	if index < 0 || index >= length {
		return 0
	}
	return index
}

// openPlayer shows the player window for one play declaration. Only one
// player is open at a time: a second episode replaces the first, and the old
// session stops so its media requests do not keep running.
func (a *App) openPlayer(play *video.Play, meta player.Meta, title string, start float64) error {
	server, err := a.playerServer()
	if err != nil {
		return err
	}
	session, err := server.Open(a.core, meta.Source, play, meta)
	if err != nil {
		return err
	}
	if a.playerWin == nil {
		win := presentation.NewWindow("播放", 1000, 640, rerender(a.playerView_))
		view, err := win.NewWebView(mygo.WebViewOptions{
			URL: "about:blank", Page: mygo.PageOptions{Session: a.dev.WebSession},
		})
		if err != nil {
			session.Close()
			win.Destroy()
			return err
		}
		a.mu.Lock()
		a.playerWin, a.playerView = win, view
		a.mu.Unlock()
		win.OnClosed(func() {
			a.mu.Lock()
			a.videoPlayGen.next()
			a.video.detailBusy = ""
			if a.playerSess != nil {
				a.playerSess.Close()
				a.playerSess = nil
			}
			a.playerView = nil
			a.playerWin = nil
			a.mu.Unlock()
		})
	}
	if old := a.playerSess; old != nil {
		old.Close()
	}
	a.mu.Lock()
	a.playerSess = session
	a.mu.Unlock()
	a.playerWin.SetTitle(title)
	a.playerWin.Show()
	a.playerWin.Focus()
	pageURL := session.URL(title, start)
	if a.dev.VideoForceHLS {
		pageURL += "&mode=hls"
	}
	if a.dev.VideoForceNative {
		pageURL += "&mode=native"
	}
	if err := a.playerView.Page().LoadURL(pageURL); err != nil {
		return err
	}
	return nil
}

// playerServer is the local media proxy, started when the first player opens.
// The trailer opens a second session on the same server, so two players do not
// need two listeners.
func (a *App) playerServer() (*player.Server, error) {
	a.mu.Lock()
	server := a.playerSrv
	a.mu.Unlock()
	if server != nil {
		return server, nil
	}
	server, err := player.NewServer()
	if err != nil {
		return nil, err
	}
	server.OnProgress = a.saveVideoProgress
	// The subtitle choice is remembered per episode next to its position, so
	// reopening the episode restores the track the viewer picked.
	server.Subtitle = a.savedVideoSubtitle
	server.OnSubtitle = a.saveVideoSubtitle
	// With nothing saved for an episode, its subtitle follows the system's
	// language order, the way the iOS client chooses.
	server.Languages = mygo.App.PreferredLanguages
	a.mu.Lock()
	a.playerSrv = server
	a.mu.Unlock()
	debugLog("video: player server started")
	return server, nil
}

// playerView_ draws the player window's toolbar; the WebView fills the rest.
func (a *App) playerView_() {
	if a.dev.Zoom > 0 {
		if c := ui.Current(); a.dev.Zoom != c.Zoom() {
			// The tools photograph the player at 125% and 150% the same way as
			// the main window: the same layout drawn larger, not a second layout.
			c.SetZoom(a.dev.Zoom)
		}
	}
	a.mu.Lock()
	title := a.video.playing
	hasSession := a.playerSess != nil
	a.mu.Unlock()
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Row().Style(style.Padding(8, 12), style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Text(title).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Grow(1))
			// TODO(mygo 1.0): this handler changes a.playerSess, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button("关闭播放").Disabled(!hasSession).OnClick(func() {
				defer bump()
				if session := a.playerSess; session != nil {
					session.Close()
					a.playerSess = nil
				}
				if a.playerView != nil {
					_, _ = a.playerView.Page().Eval("document.getElementById('v').pause(); 0")
				}
				if a.playerWin != nil {
					a.playerWin.Close()
				}
			})
		})
		ui.Divider()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.playerView != nil {
			ui.WebView(a.playerView).Style(style.Grow(1))
		}
	})
}

// saveVideoProgress stores a position report. It runs on the player server's
// goroutine, so it touches only the shelf, which has its own lock.
func (a *App) saveVideoProgress(meta player.Meta, progress player.Progress) {
	if a.shelf == nil || meta.ItemID == "" || progress.Time <= 0 {
		debugLog("video progress skipped: shelf=%v meta=%+v progress=%+v", a.shelf != nil, meta, progress)
		return
	}
	// Finished means the credits, not "a short clip is nearly over": the last
	// two percent within ten seconds of the end. Anything earlier is a
	// position worth resuming, including on a ten-second fixture.
	if progress.Paused && videoFinished(progress.Time, progress.Duration) {
		_ = a.shelf.ForgetVideo(meta.Source, meta.ItemID, meta.EpisodeID)
		return
	}
	if err := a.shelf.RecordVideo(shelf.VideoHistory{
		Source: meta.Source, ItemID: meta.ItemID, Title: meta.Title,
		LineID: meta.LineID, LineName: meta.LineName,
		EpisodeID: meta.EpisodeID, EpisodeName: meta.EpisodeName,
		Position: progress.Time, Duration: progress.Duration,
	}); err != nil {
		debugLog("video progress write failed: %v", err)
	}
}

// savedVideoSubtitle answers with the track already chosen for this episode.
func (a *App) savedVideoSubtitle(meta player.Meta) (player.Subtitle, bool) {
	if a.shelf == nil || meta.ItemID == "" {
		return player.Subtitle{}, false
	}
	choice, ok := a.shelf.VideoSubtitle(meta.Source, meta.ItemID, meta.EpisodeID)
	if !ok {
		return player.Subtitle{}, false
	}
	return player.Subtitle{Off: choice.Off, Name: choice.Name, Language: choice.Language}, true
}

// saveVideoSubtitle stores a choice without adding an episode to history.
func (a *App) saveVideoSubtitle(meta player.Meta, choice player.Subtitle) {
	if a.shelf == nil || meta.ItemID == "" {
		return
	}
	stored := &shelf.VideoSubtitle{Off: choice.Off, Name: choice.Name, Language: choice.Language}
	if ok, err := a.shelf.SetVideoSubtitle(meta.Source, meta.ItemID, meta.EpisodeID, stored); err != nil {
		debugLog("video subtitle write failed: %v", err)
	} else if !ok {
		debugLog("video subtitle skipped: episode not in history yet")
	}
}

// videoFinished is shared by the save and resume paths; otherwise a short
// clip can keep a valid position on disk but still start from zero.
func videoFinished(position, duration float64) bool {
	return duration > 0 && duration-position <= 10 && position/duration >= 0.98
}

// runVideoProbe drives the whole video path with no human clicking: search,
// details, play, then asks the player page what it decoded and saves a frame
// read back from the video element. It is only used by the development tools
// (cmd/uicheck), never by the app's own flows.
func (a *App) runVideoProbe(query, out string, quit bool) {
	report := func(ok bool, detail string) {
		a.mu.Lock()
		if !ok {
			a.video.probeErr = fmt.Errorf("video probe: %s", detail)
		}
		a.mu.Unlock()
		fmt.Printf("video-probe: ok=%v %s\n", ok, detail)
		if quit {
			mygo.App.Quit()
		}
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				report(false, fmt.Sprintf("panic: %v", r))
			}
		}()
		time.Sleep(700 * time.Millisecond)
		a.openVideo()
		a.mu.Lock()
		a.video.query = query
		a.mu.Unlock()
		a.videoWin.Update(bump)
		a.videoSearch()
		if !a.waitFor(60, func() bool {
			a.mu.Lock()
			defer a.mu.Unlock()
			return len(a.video.results) > 0 || a.video.errText != ""
		}) {
			report(false, "the video search never answered")
			return
		}
		a.mu.Lock()
		first, searchErr := video.Item{}, a.video.errText
		if len(a.video.results) > 0 {
			first = a.video.results[0]
		}
		a.mu.Unlock()
		if searchErr != "" || first.ID == "" {
			report(false, "the video search failed: "+searchErr)
			return
		}
		a.openVideoDetails(first)
		if !a.waitFor(60, func() bool {
			a.mu.Lock()
			defer a.mu.Unlock()
			return a.video.details != nil || a.video.detailErr != ""
		}) {
			report(false, "the video details never answered")
			return
		}
		a.mu.Lock()
		details, detailErr := a.video.details, a.video.detailErr
		a.mu.Unlock()
		if detailErr != "" || details == nil || len(details.Lines) == 0 || len(details.Lines[0].Episodes) == 0 {
			report(false, "the video details had no episode: "+detailErr)
			return
		}
		a.playVideo(0)
		if !a.waitFor(80, func() bool {
			a.mu.Lock()
			defer a.mu.Unlock()
			return a.playerView != nil || a.video.detailErr != ""
		}) {
			report(false, "the player window never opened")
			return
		}
		a.mu.Lock()
		playErr := a.video.detailErr
		view := a.playerView
		a.mu.Unlock()
		if playErr != "" || view == nil {
			report(false, "playback failed: "+playErr)
			return
		}
		// The page is the only thing that knows whether pixels decoded, so ask
		// it, twice, a second apart: a still frame and a running clock.
		var firstState, secondState string
		for i := 0; i < 40; i++ {
			time.Sleep(time.Second)
			raw, err := view.Page().Eval(`(() => {
				const v = document.getElementById('v');
				const failure = document.getElementById('err');
				if (!v || !failure) return JSON.stringify({ready: 0, w: 0, h: 0,
					duration: 0, time: 0, err: '', phase: 'loading-document'});
				return JSON.stringify({ready: v.readyState, w: v.videoWidth, h: v.videoHeight,
					duration: v.duration, time: v.currentTime, err: failure.textContent});
			})()`)
			if err != nil {
				report(false, "reading the player page failed: "+err.Error())
				return
			}
			state, _ := raw.(string)
			firstState = state
			var observation struct {
				Err string `json:"err"`
			}
			if err := json.Unmarshal([]byte(state), &observation); err != nil {
				report(false, "the page returned no playback state")
				return
			}
			if observation.Err != "" {
				report(false, "the player reported: "+observation.Err)
				return
			}
			if strings.Contains(state, `"w":0`) {
				continue
			}
			_, _ = view.Page().Eval("document.getElementById('v').play(); 0")
			time.Sleep(2 * time.Second)
			raw2, _ := view.Page().Eval(`(() => {
				const v = document.getElementById('v');
				return JSON.stringify({ready: v.readyState, w: v.videoWidth, h: v.videoHeight,
					duration: v.duration, time: v.currentTime, err: document.getElementById('err').textContent});
			})()`)
			secondState, _ = raw2.(string)
			break
		}
		if secondState == "" {
			report(false, "the player never decoded the media: "+firstState)
			return
		}
		decoder, _ := view.Page().Eval("document.getElementById('v').dataset.decoder || ''")
		audioDeclared, _ := view.Page().Eval("document.getElementById('v').dataset.audioDeclared || 'unknown'")
		// Inspect active cues on the showing track. Cached cues on a disabled
		// track cannot prove the right subtitles are selected at this time.
		// Video frame readback excludes the browser's text-track overlay.
		subtitleEval, _ := view.Page().Eval(`(function(v){
			var cues = 0, text = '', modes = [];
			for (var i = 0; i < v.textTracks.length; i++) {
				var t = v.textTracks[i];
				modes.push(t.mode);
				if (t.mode !== 'showing') continue;
				var c = t.activeCues;
				if (!c) continue;
				cues += c.length;
				if (!text && c.length) text = String(c[0].text || '').replace(/\s+/g, ' ').trim();
			}
			return [cues, text, modes.join(',')];
		})(document.getElementById('v'))`)
		subtitleCues, subtitleText, subtitleModes := 0.0, "", ""
		if parts, ok := subtitleEval.([]interface{}); ok && len(parts) == 3 {
			subtitleCues, _ = parts[0].(float64)
			subtitleText, _ = parts[1].(string)
			subtitleModes, _ = parts[2].(string)
		}
		audioCounter, _ := view.Page().Eval("typeof document.getElementById('v').webkitAudioDecodedByteCount === 'number' ? document.getElementById('v').webkitAudioDecodedByteCount : -1")
		audioBytes, counterAvailable := audioCounter.(float64)
		if a.dev.VideoRequireSubtitles {
			if subtitleCues <= 0 || subtitleText == "" {
				report(false, fmt.Sprintf("no active subtitle text: cues=%v modes=%v", subtitleCues, subtitleModes))
				return
			}
			if want := a.dev.VideoSubtitleText; want != "" && !strings.Contains(subtitleText, want) {
				report(false, fmt.Sprintf("wrong subtitle: want=%q got=%q", want, subtitleText))
				return
			}
		}
		if a.dev.VideoRequireAudio && (!counterAvailable || audioBytes <= 0) {
			report(false, fmt.Sprintf("audio decoding was not observed: declared=%v decodedBytes=%v", audioDeclared, audioCounter))
			return
		}
		if a.dev.VideoForceHLS && decoder != "hls.js" {
			report(false, fmt.Sprintf("the HLS.js probe used a different decoder: %v", decoder))
			return
		}
		var before, after struct {
			Ready    float64 `json:"ready"`
			W        float64 `json:"w"`
			H        float64 `json:"h"`
			Duration float64 `json:"duration"`
			Time     float64 `json:"time"`
			Err      string  `json:"err"`
		}
		_ = json.Unmarshal([]byte(firstState), &before)
		_ = json.Unmarshal([]byte(secondState), &after)
		if after.Err != "" {
			report(false, "the player reported: "+after.Err)
			return
		}
		if after.W <= 0 || after.Ready < 2 || after.Time <= before.Time {
			report(false, "the media did not play: before="+firstState+" after="+secondState)
			return
		}
		// A frame read back from the video element is the difference between
		// "the element has a size" and "pixels were decoded".
		if out != "" {
			raw, err := view.Page().Eval(`(() => {
				const v = document.getElementById('v');
				const c = document.createElement('canvas');
				c.width = v.videoWidth; c.height = v.videoHeight;
				c.getContext('2d').drawImage(v, 0, 0);
				return c.toDataURL('image/png');
			})()`)
			if err != nil {
				report(false, "reading a frame failed: "+err.Error())
				return
			}
			data, _ := raw.(string)
			if !strings.HasPrefix(data, "data:image/png;base64,") {
				report(false, "the video element produced no frame")
				return
			}
			png, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(data, "data:image/png;base64,"))
			if err != nil || len(png) < 1000 {
				report(false, "the frame was empty")
				return
			}
			if err := os.WriteFile(out, png, 0o644); err != nil {
				report(false, "writing the frame failed: "+err.Error())
				return
			}
		}
		if a.dev.VideoListOut != "" {
			a.mu.Lock()
			listWin := a.videoWin
			a.mu.Unlock()
			if listWin != nil {
				if shot, err := listWin.CapturePage(); err == nil {
					if werr := os.WriteFile(a.dev.VideoListOut, shot, 0o644); werr == nil {
						debugLog("video: list capture %s (%d bytes)", a.dev.VideoListOut, len(shot))
					} else {
						report(false, "writing the result-list capture: "+werr.Error())
					}
				}
			}
		}
		if a.dev.PlayerOut != "" {
			// The window, not the frame: what is being looked at here is where
			// the toolbar and the picture sit at 125% and 150%.
			if win := a.PlayerWindow(); win != nil {
				if shot, err := win.CapturePage(); err == nil {
					if werr := os.WriteFile(a.dev.PlayerOut, shot, 0o644); werr == nil {
						debugLog("video: player capture %s (%d bytes)", a.dev.PlayerOut, len(shot))
					} else {
						report(false, "writing the player capture: "+werr.Error())
					}
				}
			}
		}
		if a.dev.VideoTrailer {
			if err := a.probeTrailer(first); err != nil {
				report(false, err.Error())
				return
			}
		}
		// Pausing makes the page report its position; the shelf is what the
		// window would resume from next time.
		_, _ = view.Page().Eval("document.getElementById('v').pause(); 0")
		key := a.videoKey()
		episodeID := details.Lines[0].Episodes[0].ID
		var saved shelf.VideoHistory
		if !a.waitFor(60, func() bool {
			entry, ok := a.shelf.VideoProgress(key, first.ID, episodeID)
			if ok && entry.Position >= after.Time-0.4 && entry.Position > 0 {
				saved = entry
				return true
			}
			return false
		}) {
			report(false, "the pause event never saved the actual position")
			return
		}
		// Read a fresh shelf from disk, then use the real Continue Watching
		// action. Never synthesize a progress POST or set currentTime here.
		reopened, err := shelf.Open(a.core.DataDir())
		if err != nil {
			report(false, "reopening persisted history failed: "+err.Error())
			return
		}
		disk, ok := reopened.VideoProgress(key, first.ID, episodeID)
		if !ok || disk.Position < after.Time-0.4 {
			report(false, fmt.Sprintf("the disk position did not match the page: %+v", disk))
			return
		}
		oldURL, _ := view.Page().Eval("location.href")
		a.videoResume(saved)
		var resumed float64
		if !a.waitFor(100, func() bool {
			currentURL, err := view.Page().Eval("location.href")
			if err != nil || currentURL == oldURL {
				return false
			}
			position, err := view.Page().Eval("document.getElementById('v') ? document.getElementById('v').currentTime : 0")
			resumed, _ = position.(float64)
			return err == nil && resumed >= disk.Position-0.3
		}) {
			report(false, fmt.Sprintf("resume failed: saved=%.3f observed=%.3f", disk.Position, resumed))
			return
		}
		report(true, fmt.Sprintf("frame=%s decoder=%v audioDeclared=%v audioDecodedBytes=%v activeSubtitleCues=%v subtitle=%q subtitleModes=%v size=%vx%v duration=%.1f time=%.2f->%.2f disk=%s@%.3fs reopened=%.3fs",
			out, decoder, audioDeclared, audioCounter, subtitleCues, subtitleText, subtitleModes, after.W, after.H, after.Duration, before.Time, after.Time,
			disk.EpisodeName, disk.Position, resumed))
	}()
}

// playerPageState is what the episode's player says about itself: the address
// it is on, the media it holds, how far it has played, what it decoded and
// which subtitle track is showing.
type playerPageState struct {
	Href     string  `json:"href"`
	Src      string  `json:"src"`
	Time     float64 `json:"time"`
	Paused   bool    `json:"paused"`
	Audio    float64 `json:"audio"`
	Tracks   string  `json:"tracks"`
	Cue      string  `json:"cue"`
	CueCount float64 `json:"cueCount"`
}

// probeTrailer plays the source's trailer beside the episode and checks, item
// by item, that the episode did not move: the page it is on, the media it
// holds, its position, its decoded audio and the subtitle track it shows. A
// trailer that quietly replaced any of those would be a second player
// pretending to be one.
func (a *App) probeTrailer(item video.Item) error {
	a.mu.Lock()
	view := a.playerView
	a.mu.Unlock()
	if view == nil {
		return fmt.Errorf("the episode's player window is gone")
	}
	if videoTrailer(item) == nil {
		return fmt.Errorf("the source declares no playable trailer: %v", item.Extra)
	}
	read := func() (playerPageState, error) {
		var state playerPageState
		raw, err := view.Page().Eval(`(function () {
  var v = document.getElementById('v');
  if (!v) return '';
  var tracks = [], cue = '', cues = 0;
  for (var i = 0; i < v.textTracks.length; i++) {
    var t = v.textTracks[i];
    tracks.push(t.language + '/' + (t.label || '') + '/' + t.mode);
    if (t.mode !== 'showing' || !t.activeCues) continue;
    cues += t.activeCues.length;
    if (!cue && t.activeCues.length) cue = String(t.activeCues[0].text || '').replace(/[\s]+/g, ' ').trim();
  }
  return JSON.stringify({
    href: location.href, src: v.currentSrc || '', time: v.currentTime,
    paused: v.paused,
    audio: typeof v.webkitAudioDecodedByteCount === 'number' ? v.webkitAudioDecodedByteCount : -1,
    tracks: tracks.join('|'), cue: cue, cueCount: cues
  });
})()`)
		if err != nil {
			return state, err
		}
		text, _ := raw.(string)
		if text == "" {
			return state, fmt.Errorf("the episode's page holds no player")
		}
		if err := json.Unmarshal([]byte(text), &state); err != nil {
			return state, fmt.Errorf("%w: %s", err, text)
		}
		return state, nil
	}
	before, err := read()
	if err != nil {
		return err
	}
	a.playTrailer(item)
	var trailerURL string
	if !a.waitFor(150, func() bool {
		a.mu.Lock()
		trailer := a.trailerView
		a.mu.Unlock()
		if trailer == nil {
			return false
		}
		width, err := trailer.Page().Eval("document.getElementById('v') ? document.getElementById('v').videoWidth : 0")
		if err != nil {
			return false
		}
		if n, ok := width.(float64); !ok || n <= 0 {
			return false
		}
		raw, _ := trailer.Page().Eval("location.href")
		trailerURL, _ = raw.(string)
		return trailerURL != ""
	}) {
		a.mu.Lock()
		trailer := a.trailerView
		a.mu.Unlock()
		if trailer == nil {
			return fmt.Errorf("the trailer window was never made")
		}
		href, _ := trailer.Page().Eval("location.href")
		ready, _ := trailer.Page().Eval("document.readyState + ' ' + (document.getElementById('err') ? document.getElementById('err').textContent : 'no page')")
		return fmt.Errorf("the trailer never decoded in its own window: href=%v ready=%v", href, ready)
	}
	time.Sleep(1500 * time.Millisecond)
	after, err := read()
	if err != nil {
		return err
	}
	switch {
	case after.Href != before.Href:
		return fmt.Errorf("the episode's page moved while the trailer played: %s -> %s", before.Href, after.Href)
	case after.Src != before.Src:
		return fmt.Errorf("the episode's media changed while the trailer played: %s -> %s", before.Src, after.Src)
	case after.Paused || after.Time <= before.Time:
		return fmt.Errorf("the episode stopped while the trailer played: paused=%v time=%.2f->%.2f",
			after.Paused, before.Time, after.Time)
	case after.Tracks != before.Tracks:
		return fmt.Errorf("the subtitle track changed while the trailer played: %s -> %s", before.Tracks, after.Tracks)
	case before.Audio >= 0 && after.Audio < before.Audio:
		return fmt.Errorf("the episode's decoded audio went backwards: %v -> %v", before.Audio, after.Audio)
	case before.CueCount > 0 && after.CueCount == 0:
		return fmt.Errorf("the episode lost its subtitle cue while the trailer played: %q -> %q", before.Cue, after.Cue)
	}
	if trailerURL == before.Href {
		return fmt.Errorf("the trailer plays in the episode's own page: %s", trailerURL)
	}
	// A trailer is watched, not resumed: nothing about it may reach the shelf,
	// or the episode's saved position and subtitle choice would be its.
	if a.shelf != nil {
		for _, entry := range a.shelf.VideoHistory(50) {
			if entry.Source == a.videoKey() && entry.ItemID == item.ID && entry.EpisodeID == "" {
				return fmt.Errorf("the trailer wrote a history entry: %+v", entry)
			}
		}
	}
	debugLog("video: trailer %s played beside the episode at %s, which stayed at %s", trailerURL, before.Src, after.Src)
	a.mu.Lock()
	a.video.notice = "预告片在单独的窗口播放，正片未受影响"
	a.mu.Unlock()
	return nil
}

// PlayerWindow is the player window, for the tools that photograph it at the
// scales a desktop can be set to.
func (a *App) PlayerWindow() *mygo.Window {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.playerWin
}

// VideoProbeError lets the development command return a failing exit status
// when its actual playback/progress/resume observation failed.
func (a *App) VideoProbeError() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.video.probeErr
}

// waitFor polls a condition for up to n tenths of a second.
func (a *App) waitFor(tenths int, done func() bool) bool {
	for i := 0; i < tenths; i++ {
		if done() {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return done()
}
