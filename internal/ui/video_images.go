package ui

import (
	"hash/fnv"
	"strconv"
	"sync"

	"github.com/laincat/veneracat-core/video"
)

// The video list's artwork is per-source media: a poster or the keyframe the
// source names, fetched through the source's own cookies and referer the way
// playback is. This file holds the rules around that, which are what the checks
// assert; the drawing and the requests are wired in the next change.

// videoRowHeight is the height of one result row, in DIPs. The list decides which
// rows get their poster from the scroll offset, which is only possible with rows
// of one height.
const videoRowHeight = 88

// posterWanted reports whether the row at index is in the visible window of a
// list scrolled to offset. A long result list must not fetch every poster at
// once: the rows below the fold ask when they come into view.
func posterWanted(offset, viewport float64, index, count int) bool {
	if index < 0 || index >= count || viewport <= 0 || offset < 0 {
		return false
	}
	first := int(offset / videoRowHeight)
	last := int((offset + viewport) / videoRowHeight)
	return index >= first && index <= last
}

// videoPoster is the artwork a result row shows, if the source named one: the
// cover, or the keyframe of the item itself.
func videoPoster(item video.Item) string {
	return firstNonEmpty(item.Cover, item.Extra["keyframe"])
}

// videoTrailer is the trailer a result declares, or nil when it declares none or
// declares something that cannot be played.
func videoTrailer(item video.Item) *video.Play {
	play := &video.Play{URL: firstNonEmpty(item.Extra["trailerUrl"], item.Extra["trailer"]), Format: video.FormatAuto}
	if play.Validate() != nil {
		return nil
	}
	return play
}

// videoArtName is the cache key of one poster. Ids repeat between providers, so
// the key carries the provider and the address.
func videoArtName(key, url string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(url))
	return "video/" + key + "/" + strconv.FormatUint(h.Sum64(), 16)
}

// posterCache remembers which posters were asked for. A window rebuilds its body
// on every change, so "this row is visible" alone would ask again on each
// rebuild; the answer, failures included, is kept until the list is replaced.
type posterCache struct {
	mu    sync.Mutex
	asked map[string]bool
}

// claim reports whether this caller is the one that should fetch url, and
// remembers it either way.
func (c *posterCache) claim(url string) bool {
	if url == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.asked == nil {
		c.asked = map[string]bool{}
	}
	if c.asked[url] {
		return false
	}
	c.asked[url] = true
	return true
}

// reset forgets every answer, for a new list.
func (c *posterCache) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked = map[string]bool{}
}
