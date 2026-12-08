package ui

import "testing"

// The caption names where the window is, and it is the only place that says so:
// the content no longer repeats the window's name. A comic that is open wins
// over the screen behind it, and an empty search field is a screen, not a query.
func TestPageTitleFollowsTheScreen(t *testing.T) {
	a := &App{}
	cases := []struct {
		mode  int
		open  bool
		query string
		want  string
	}{
		{mode: 0, want: "搜索"},
		{mode: 0, query: "one piece", want: "搜索：one piece"},
		{mode: 0, query: "   ", want: "搜索"},
		{mode: 1, want: "浏览"},
		{mode: 2, query: "ignored", want: "书架"},
		{mode: 3, want: "分类"},
		{mode: 4, want: "源收藏"},
		{mode: 1, open: true, want: "浏览"},
	}
	for _, tc := range cases {
		a.mode, a.open, a.query = tc.mode, tc.open, tc.query
		if got := a.pageTitle(); got != tc.want {
			t.Fatalf("mode %d open %v query %q: %q, want %q", tc.mode, tc.open, tc.query, got, tc.want)
		}
	}
	// An open comic is named in the caption, whatever screen it was opened from.
	a.open, a.detailComic.Title, a.mode = true, "海贼王", 0
	if got := a.pageTitle(); got != "海贼王" {
		t.Fatalf("open comic: %q", got)
	}
}
