package ui

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo"
)

// A reader that is closed and opened again has to come back to the chapter and
// the place it was left at. Reloading the page in the same web view proves the
// page stores its place, which is already checked; it does not prove that the
// window comes back at all, because the window and its page are destroyed with
// it. This is the check for the second half: the reader is closed the way the
// window's own close button closes it, opened again through the chapter list,
// and asked where it is both times.

// readerPlace is what the reader page says about where reading is: the chapter
// it has, and the page the place node reports.
type readerPlace struct {
	Chapter string `json:"chapter"`
	Page    int    `json:"page"`
	Pages   int    `json:"pages"`
	Percent int    `json:"percent"`
	Offset  int    `json:"offset"`
	Text    string `json:"text"`
}

func (p readerPlace) String() string {
	return fmt.Sprintf("%s: %s (offset %d)", p.Chapter, p.Text, p.Offset)
}

// readerPlaceJS asks the page, not the window: the chapter title it holds and
// the place node it draws.
const readerPlaceJS = `(function () {
  var node = document.getElementById('place');
  var num = function (v) { return v ? Number(v) : 0; };
  return JSON.stringify({
    chapter: document.title,
    page: node ? num(node.dataset.page) : 0,
    pages: node ? num(node.dataset.pages) : 0,
    percent: node ? num(node.dataset.percent) : 0,
    offset: Math.round(window.scrollY || document.documentElement.scrollTop || 0),
    text: node ? node.textContent.trim() : ''
  });
})()`

// ReaderReopenForCheck closes the reader window for real, opens the same comic
// again from its chapter list, and fails unless the second visit lands on the
// chapter and page the first one was left at.
func (a *App) ReaderReopenForCheck() (before, after readerPlace, err error) {
	// The reader opens when the detail page answers, so the window may not be
	// there yet when a tool asks.
	var view *mygo.WebView
	for i := 0; i < 400; i++ {
		if view = a.ReaderForCheck(); view != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if view == nil {
		return before, after, fmt.Errorf("the reader window was never opened")
	}
	if before, err = waitForReaderPlace(view, 40*time.Second); err != nil {
		return before, after, fmt.Errorf("before closing: %w", err)
	}
	// Read into the chapter. The page scrolls itself, so the place that is
	// stored below is the one the reader records, not one the probe makes up.
	if _, err := view.Page().Eval(`(function () {
  var room = document.body.scrollHeight - innerHeight;
  if (room > 200) scrollTo(0, Math.round(room * 55 / 100));
  return 0;
})()`); err != nil {
		return before, after, fmt.Errorf("scrolling into the chapter: %w", err)
	}
	if before, err = waitForReaderPlace(view, 20*time.Second); err != nil {
		return before, after, fmt.Errorf("after scrolling: %w", err)
	}
	if before.Offset < 100 || before.Percent <= 0 {
		return before, after, fmt.Errorf("the reader did not move into the chapter: %s", before)
	}
	log.Printf("reopen: leaving the reader at %s", before)

	a.readerMu.Lock()
	win := a.readerWin
	a.readerMu.Unlock()
	if win == nil {
		return before, after, fmt.Errorf("the reader window is gone before it could be closed")
	}
	// The window's own close button ends in this call: the frame is the app's
	// caption, and its controls are the system's.
	win.Close()
	for i := 0; i < 100 && !win.IsDestroyed(); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if !win.IsDestroyed() {
		return before, after, fmt.Errorf("the reader window did not close")
	}
	// A window that closed but kept its page is the bug this checks for, seen
	// the other way round: the page has to go with the window.
	for i := 0; i < 50 && !view.IsDestroyed(); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if !view.IsDestroyed() {
		return before, after, fmt.Errorf("the closed reader window kept its page")
	}

	// Open the same comic again through the chapter list, which is what a
	// person does after closing the reader by mistake.
	a.mu.Lock()
	index := a.readerChapter
	a.mu.Unlock()
	log.Printf("reopen: closing done, opening chapter %d again", index)
	a.openReader(index)

	var reopened *mygo.WebView
	for i := 0; i < 150; i++ {
		if v := a.ReaderForCheck(); v != nil && v != view && !v.IsDestroyed() {
			reopened = v
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if reopened == nil {
		return before, after, fmt.Errorf("the reader window did not come back")
	}
	if after, err = waitForReaderPlace(reopened, 45*time.Second); err != nil {
		return before, after, fmt.Errorf("after reopening: %w", err)
	}
	log.Printf("reopen: the reader came back at %s", after)

	if after.Chapter != before.Chapter {
		return before, after, fmt.Errorf("came back to a different chapter: %q, was %q", after.Chapter, before.Chapter)
	}
	if after.Page != before.Page || after.Pages != before.Pages {
		return before, after, fmt.Errorf("came back to page %d of %d, was page %d of %d: %s, was %s",
			after.Page, after.Pages, before.Page, before.Pages, after, before)
	}
	if after.Percent != before.Percent {
		// The percentage is how far into the chapter the page is, and it is
		// recorded by the app as well. The two can differ by a point when the
		// page lands on the top of its page rather than the percentage that
		// pointed into it, so this is reported rather than required to match.
		log.Printf("reopen: percent moved from %d%% to %d%%", before.Percent, after.Percent)
		if d := after.Percent - before.Percent; d < -3 || d > 3 {
			return before, after, fmt.Errorf("came back to %d%%, was %d%%: %s, was %s",
				after.Percent, before.Percent, after, before)
		}
	}
	if after.Offset != before.Offset {
		// A pixel offset is not the place: a chapter above the place is drawn
		// unmeasured until it is scrolled to, so the same offset points inside
		// a neighbour page on the next visit. This is here for the log, so a
		// drift that also moves the page is visible in the same line.
		log.Printf("reopen: offset moved from %d to %d, same page", before.Offset, after.Offset)
	}
	return before, after, nil
}

// ReaderPlaceForCheck reports where the app's own reader says it is, and which
// of its chapter buttons it offers. Both edges of the chapter list can be
// checked with it: the first chapter has a next and no previous, the last the
// other way round, and neither may leave the chapter it is in.
func (a *App) ReaderPlaceForCheck() (string, error) {
	var view *mygo.WebView
	for i := 0; i < 400; i++ {
		if view = a.ReaderForCheck(); view != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if view == nil {
		return "", fmt.Errorf("the reader window was never opened")
	}
	at, err := waitForReaderPlace(view, 40*time.Second)
	if err != nil {
		return "", err
	}
	nav, err := view.Page().Eval(`(function () {
  return [['prev', document.getElementById('prev')], ['next', document.getElementById('next')]]
    .map(function (pair) {
      var el = pair[1];
      return pair[0] + '=' + (el ? (el.hidden ? 'hidden' : 'shown') : 'absent');
    }).join(',');
})()`)
	if err != nil {
		return "", fmt.Errorf("reading the chapter buttons: %w", err)
	}
	return fmt.Sprintf("%s | %s | %v", at.Chapter, at.Text, nav), nil
}

// waitForReaderPlace waits until the page reports a place and stops moving, so
// that a read taken while the chapter is still growing is not compared with
// one taken after it settled.
func waitForReaderPlace(view *mygo.WebView, limit time.Duration) (readerPlace, error) {
	deadline := time.Now().Add(limit)
	var last readerPlace
	stable := 0
	var lastErr error
	for time.Now().Before(deadline) {
		now, err := readReaderPlace(view)
		if err != nil {
			lastErr = err
		} else if now.Text != "" && now.Page > 0 {
			if now == last {
				stable++
				if stable >= 3 {
					return now, nil
				}
			} else {
				stable = 0
			}
			last = now
			lastErr = nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	if lastErr != nil {
		return last, fmt.Errorf("the page never settled: %w", lastErr)
	}
	return last, fmt.Errorf("the page never reported a place (%q after %v)", last.Text, limit)
}

func readReaderPlace(view *mygo.WebView) (readerPlace, error) {
	var at readerPlace
	raw, err := view.Page().Eval(readerPlaceJS)
	if err != nil {
		return at, err
	}
	text, ok := raw.(string)
	if !ok {
		return at, fmt.Errorf("the page answered %T, not JSON", raw)
	}
	if err := json.Unmarshal([]byte(text), &at); err != nil {
		return at, fmt.Errorf("%w: %s", err, text)
	}
	return at, nil
}
