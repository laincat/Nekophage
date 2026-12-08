package ui

import (
	"testing"

	"github.com/laincat/veneracat-core/video"
)

// Only the rows in view ask for a poster: the ones above the fold come first, and
// scrolling adds the next rows rather than the whole list.
func TestPosterWantedFollowsTheVisibleWindow(t *testing.T) {
	const viewport = 10.0 * videoRowHeight // ten rows of room
	// At the top, rows 0..10 are in view: ten whole rows and the one the window
	// cuts in half.
	for index := 0; index <= 10; index++ {
		if !posterWanted(0, viewport, index, 100) {
			t.Fatalf("row %d is in view at the top but was refused", index)
		}
	}
	for _, index := range []int{-1, 11, 12, 99, 100} {
		if posterWanted(0, viewport, index, 100) {
			t.Fatalf("row %d is not in view but was asked for", index)
		}
	}
	// Scrolled one row down: the first row is gone and the eleventh is in.
	if posterWanted(videoRowHeight, viewport, 0, 100) {
		t.Fatal("row 0 is still asked for after scrolling past it")
	}
	if !posterWanted(videoRowHeight, viewport, 11, 100) {
		t.Fatal("row 11 never asks once it scrolls into view")
	}
	// A list shorter than the window asks for every row it has.
	if posterWanted(0, viewport, 3, 4) != true || posterWanted(0, viewport, 4, 4) {
		t.Fatal("a short list asks for rows it does not have")
	}
	// Nothing is asked before the list has a size.
	if posterWanted(0, 0, 0, 10) {
		t.Fatal("a list with no viewport asked for posters")
	}
}

// One request per poster, however often the window rebuilds.
func TestPosterCacheAsksOnce(t *testing.T) {
	var cache posterCache
	if !cache.claim("https://example/a.png") {
		t.Fatal("the first claim was refused")
	}
	for i := 0; i < 5; i++ {
		if cache.claim("https://example/a.png") {
			t.Fatalf("claim %d asked for the same poster again", i)
		}
	}
	if !cache.claim("https://example/b.png") {
		t.Fatal("a different poster was refused")
	}
	cache.reset()
	if !cache.claim("https://example/a.png") {
		t.Fatal("a new list did not ask again")
	}
	if cache.claim("") {
		t.Fatal("an empty url was asked for")
	}
}

// The trailer is the one the source declares, and a bad one is no trailer at
// all: the button must not appear for a URL that cannot be played.
func TestVideoTrailerComesFromTheSource(t *testing.T) {
	item := video.Item{Extra: map[string]string{"trailerUrl": "https://example/trailer.mp4"}}
	if play := videoTrailer(item); play == nil || play.URL != "https://example/trailer.mp4" {
		t.Fatalf("trailer = %+v", play)
	}
	item = video.Item{Extra: map[string]string{"trailer": "https://example/other.m3u8"}}
	if play := videoTrailer(item); play == nil || play.URL != "https://example/other.m3u8" {
		t.Fatalf("trailer fallback = %+v", play)
	}
	for _, empty := range []video.Item{{}, {Extra: map[string]string{"trailer": ""}}} {
		if play := videoTrailer(empty); play != nil {
			t.Fatalf("a source with no trailer produced %+v", play)
		}
	}
	// The poster prefers the cover, and falls back to the keyframe.
	if got := videoPoster(video.Item{Cover: "c", Extra: map[string]string{"keyframe": "k"}}); got != "c" {
		t.Fatalf("poster = %q", got)
	}
	if got := videoPoster(video.Item{Extra: map[string]string{"keyframe": "k"}}); got != "k" {
		t.Fatalf("poster fallback = %q", got)
	}
}
