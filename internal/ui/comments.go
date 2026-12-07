package ui

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/laincat/nekophage/internal/core"
)

// The comment thread of a comic.
//
// Twenty of the official sources declare `loadComments` and thirteen declare
// `sendComment`; this client called neither, so for those sources the thread was
// simply unreachable. A source that keeps no comments gets no button rather than
// an empty window: "no comments yet" and "this source has no comments" are
// different facts.

// commentsState is one comic's thread.
type commentsState struct {
	win  *mygo.Window
	open bool
	key  string
	id   string
	sub  string

	busy    bool
	errText string
	notice  string
	page    int
	maxPage int
	list    []core.Comment
	draft   string
	// replyTo is the comment being answered; "" for a new thread entry.
	replyTo  string
	replyWho string
	// repliesTo is the comment whose replies are on screen; empty shows the
	// thread itself. repliesWho is its author, for the breadcrumb.
	repliesTo  string
	repliesWho string
	// canSend and canLike are read once when the window opens: asking Core on
	// every repaint would run a source call inside the render path.
	canSend bool
	canLike bool
	// lifetime belongs to this window. Closing it stops reads and writes
	// instead of leaving them on their own timeout.
	lifetime context.Context
	cancel   context.CancelFunc
	mu       sync.Mutex
}

// openComments shows the thread, or focuses it when it is already open for this
// comic.
func (a *App) openComments() {
	key, comic := a.currentKey(), a.detailComic
	c := &a.comments
	if c.win != nil && c.open && c.key == key && c.id == comic.ID {
		c.win.Show()
		c.win.Focus()
		return
	}
	*c = commentsState{key: key, id: comic.ID, sub: a.detail.SubID, page: 1,
		// Whether the source can post or vote is asked after the window exists:
		// answering it means loading and compiling the source's script, which
		// used to happen while the window was still being built, so the window
		// waited for it with no lifetime to stop it.
		canSend: false, canLike: false}
	c.lifetime, c.cancel = context.WithCancel(context.Background())
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:   "评论",
		Width:   720,
		Height:  620,
		Content: ui.View(rerender(func() { a.commentsView() })),
	})
	c.win, c.open = win, true
	a.askCommentCapabilities()
	win.OnClosed(func() {
		c.mu.Lock()
		if c.cancel != nil {
			c.cancel()
			c.cancel = nil
		}
		c.mu.Unlock()
		c.open = false
	})
	win.Show()
	win.Focus()
	a.loadComments(1)
}

// CommentsWindow is the open thread window, or nil.
func (a *App) CommentsWindow() *mygo.Window { return a.comments.win }

// OpenCommentsForCheck opens the thread from the current details, for the
// screenshot tool.
func (a *App) OpenCommentsForCheck() { a.openComments() }

// CommentsForCheck reports what the comment window is showing: how many comments
// it holds, the first one's author and body, and any error it is displaying.
//
// Reading the window by its pixels cannot tell a thread from an empty page — the
// two captures differ by a few hundred bytes — so a check has to ask the window
// what it has rather than compare images.
func (a *App) CommentsForCheck() (count int, author, body, errText string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	count = len(a.comments.list)
	if count > 0 {
		author, body = a.comments.list[0].UserName, a.comments.list[0].Content
	}
	return count, author, body, a.comments.errText
}

// askCommentCapabilities asks Core whether this source posts and votes.
//
// It runs beside the window rather than inside opening it, because the answer
// means compiling the source's script: doing that in the open path made the
// window wait on the source. The question is asked under the thread's lifetime,
// so closing the window drops it like any other read.
func (a *App) askCommentCapabilities() {
	c := &a.comments
	key := c.key
	go func() {
		ctx, cancel := a.commentsContext()
		defer cancel()
		ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		send, like := a.core.CanSendComment(ctx, key), a.core.CanLikeComment(ctx, key)
		a.mu.Lock()
		c.canSend, c.canLike = send, like
		win := c.win
		a.mu.Unlock()
		if win != nil {
			win.Update(bump)
		}
	}()
}

// commentsContext belongs to the currently open thread. Closing the window
// cancels every read or write derived from it.
func (a *App) commentsContext() (context.Context, context.CancelFunc) {
	c := &a.comments
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.open {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return ctx, func() {}
	}
	if c.lifetime == nil {
		c.lifetime, c.cancel = context.WithCancel(context.Background())
	}
	return context.WithCancel(c.lifetime)
}
func (a *App) loadComments(page int) {
	c := &a.comments
	if page < 1 {
		page = 1
	}
	a.mu.Lock()
	c.busy, c.errText = true, ""
	key, id, sub, replyTo := c.key, c.id, c.sub, c.repliesTo
	a.mu.Unlock()
	a.comments.win.Update(bump)
	go func() {
		ctx, cancel := a.commentsContext()
		defer cancel()
		ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		res, err := a.core.Comments(ctx, key, id, sub, page, replyTo)
		a.win.Update(func() {
			defer bump()
			a.mu.Lock()
			defer a.mu.Unlock()
			c.busy = false
			if err != nil {
				c.errText = explain(err)
				return
			}
			c.list, c.page, c.maxPage = res.Comments, page, res.MaxPage
			if c.maxPage > 0 && c.page > c.maxPage {
				c.page = c.maxPage
			}
		})
		a.comments.win.Update(bump)
	}()
}

// showReplies loads the replies to one comment.
//
// A thread's count is the source's answer to "are there replies"; reading them is
// a second call with replyTo set, and the way back has to be visible or the user
// is stuck inside one comment.
func (a *App) showReplies(one core.Comment) {
	c := &a.comments
	a.mu.Lock()
	c.repliesTo, c.repliesWho = one.ID, one.UserName
	c.errText, c.notice = "", ""
	a.mu.Unlock()
	a.loadComments(1)
}

// showThread returns to the thread itself.
func (a *App) showThread() {
	c := &a.comments
	a.mu.Lock()
	c.repliesTo, c.repliesWho = "", ""
	c.errText, c.notice = "", ""
	a.mu.Unlock()
	a.loadComments(1)
}

// likeComment votes on one comment and reads the page again, because a source
// may report the new score only on the next read.
func (a *App) likeComment(one core.Comment, isLike bool) {
	c := &a.comments
	a.mu.Lock()
	c.busy, c.errText, c.notice = true, "", ""
	key, id, sub := c.key, c.id, c.sub
	a.mu.Unlock()
	a.comments.win.Update(bump)
	go func() {
		ctx, cancel := a.commentsContext()
		defer cancel()
		ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		err := a.core.LikeComment(ctx, key, id, sub, one.ID, isLike)
		a.win.Update(func() {
			defer bump()
			a.mu.Lock()
			c.busy = false
			if err != nil {
				c.errText = explain(err)
			}
		})
		a.comments.win.Update(bump)
		if err == nil {
			a.loadComments(c.page)
		}
	}()
}

// sendComment posts the draft and reloads the thread, because sources differ in
// whether they keep the new comment in the response.
func (a *App) sendComment() {
	c := &a.comments
	text := c.draft
	if text == "" {
		return
	}
	a.mu.Lock()
	c.busy, c.errText, c.notice = true, "", ""
	key, id, sub, replyTo := c.key, c.id, c.sub, c.replyTo
	a.mu.Unlock()
	a.comments.win.Update(bump)
	go func() {
		ctx, cancel := a.commentsContext()
		defer cancel()
		ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		err := a.core.SendComment(ctx, key, id, sub, text, replyTo)
		a.win.Update(func() {
			defer bump()
			a.mu.Lock()
			c.busy = false
			if err != nil {
				c.errText = explain(err)
				return
			}
			c.draft, c.replyTo, c.replyWho = "", "", ""
			c.notice = "已发送"
		})
		a.comments.win.Update(bump)
		if err == nil {
			a.loadComments(1)
		}
	}()
}

// commentsView draws the thread, its pages and the box to write in.
func (a *App) commentsView() {
	a.mu.Lock()
	c := &a.comments
	busy, canLike, errText, notice := c.busy, c.canLike, c.errText, c.notice
	list, page, maxPage := c.list, c.page, c.maxPage
	replyTo, replyWho := c.replyTo, c.replyWho
	threadOf, threadWho := c.repliesTo, c.repliesWho
	draft := c.draft
	a.mu.Unlock()

	draftSig := strSignal("comments-draft", func() string { return draft })

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(s.Padding(8, 12), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Textf("第 %d 页", page).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if maxPage > 0 {
				ui.Textf("/ %d", maxPage).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
			ui.Spacer()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if busy {
				ui.Spinner()
				ui.Text("正在读取…").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
			ui.Button("上一页").Disabled(busy || page <= 1).OnClick(func() {
				defer bump()
				a.loadComments(page - 1)
			})
			ui.Button("下一页").Disabled(busy || maxPage == 0 || page >= maxPage).OnClick(func() {
				defer bump()
				a.loadComments(page + 1)
			})
			ui.Button("刷新").Disabled(busy).OnClick(func() {
				defer bump()
				a.loadComments(page)
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if threadOf != "" {
			ui.Row().Style(s.Padding(8, 12), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Textf("回复 %s 的评论", threadWho).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				ui.Spacer()
				ui.Button("返回全部评论").OnClick(func() {
					defer bump()
					a.showThread()
				})
			})
		}
		ui.Divider()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if errText != "" {
			ui.Text(errText).Style(s.Padding(8, 12), s.FontSize(12), s.TextColor(s.Palette.Danger)).Selectable()
		}
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case busy && len(list) == 0:
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
		case len(list) == 0:
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text("这一页没有评论。").Style(s.TextColor(s.Palette.TextMuted))
			})
		default:
			rows := make([]int, len(list))
			for i := range list {
				rows[i] = i
			}
			ui.List(rows, func(i int) int { return i }, func(i int, r ui.ListRow) {
				one := list[i]
				ui.Column().Style(s.Padding(8, 12), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(one.UserName).Style(s.FontSize(12), s.FontWeight(s.Bold))
						if one.Time != "" {
							ui.Text(one.Time).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						}
						if one.Score != "" {
							ui.Textf("· %s", one.Score).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						}
						if one.IsLiked {
							ui.Text("· 已赞").Style(s.FontSize(11), s.TextColor(s.Palette.Accent))
						}
					})
					ui.Text(one.Content).Style(s.FontSize(13)).Selectable()
					ui.Row().Style(s.Gap(8)).Children(func() {
						if one.ReplyCount > 0 && one.ID != "" && threadOf == "" {
							// The count is the source's word that replies exist;
							// reading them is a second call.
							ui.Button(fmt.Sprintf("%d 条回复", one.ReplyCount)).OnClick(func() {
								defer bump()
								a.showReplies(one)
							})
						} else if one.ReplyCount > 0 {
							ui.Textf("%d 条回复", one.ReplyCount).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						}
						// A source that votes gets a control; sending false is how
						// the same button takes the vote back.
						if canLike && one.ID != "" {
							label := "赞"
							if one.IsLiked {
								label = "取消赞"
							}
							ui.Button(label).Disabled(busy).OnClick(func() {
								defer bump()
								a.likeComment(one, !one.IsLiked)
							})
						}
						if c.canSend {
							// TODO(mygo 1.0): this handler changes c.replyTo, c.replyWho, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							ui.Button("回复").OnClick(func() {
								defer bump()
								a.mu.Lock()
								c.replyTo, c.replyWho = one.ID, one.UserName
								a.mu.Unlock()
								a.comments.win.Update(bump)
							})
						}
					})
				})
			}).Style(s.Grow(1))
		}
		ui.Divider()
		ui.Column().Style(s.Padding(8, 12), s.Gap(6)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if notice != "" {
				ui.Text(notice).Style(s.FontSize(11), s.TextColor(s.Palette.Accent))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if replyTo != "" {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Textf("回复 %s", replyWho).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					ui.Button("取消").OnClick(func() {
						defer bump()
						a.mu.Lock()
						c.replyTo, c.replyWho = "", ""
						a.mu.Unlock()
						a.comments.win.Update(bump)
					})
				})
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(draftSig).OnChange(func() {
					a.mu.Lock()
					c.draft = draftSig.Get()
					a.mu.Unlock()
				}).Placeholder("写点什么…").Label("评论内容").Style(s.Grow(1))
				if busy {
					ui.Spinner()
				} else {
					ui.PrimaryButton("发送").Disabled(func() bool { return draftSig.Get() == "" }).OnClick(func() {
						defer bump()
						a.mu.Lock()
						c.draft = draftSig.Get()
						a.mu.Unlock()
						a.sendComment()
						draftSig.Set("")
					})
				}
			})
		})
	})
}
