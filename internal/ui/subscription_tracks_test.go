package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/laincat/nekophage/internal/core"
	"github.com/laincat/nekophage/internal/sourceapi"
	"github.com/laincat/veneracat-core/gohost/library"
	"github.com/laincat/veneracat-core/subscription"
)

func trackRow(key, version string, status subscription.Status) subscription.Row {
	return subscription.Row{
		Entry:  subscription.Entry{Name: key, Key: key, Version: version},
		Status: status,
	}
}

func trackOf(docs []laneDocument, lane subscriptionLane) (laneDocument, bool) {
	for _, doc := range docs {
		if doc.Lane == lane {
			return doc, true
		}
	}
	return laneDocument{}, false
}

func mergedRow(rows []comicTrackRow, key string) (comicTrackRow, bool) {
	for _, row := range rows {
		if row.Key == key {
			return row, true
		}
	}
	return comicTrackRow{}, false
}

// The same key in more than one track has to resolve to the highest track that
// lists it: main over extended over MOD. The order of the documents handed in
// must not matter, only their tracks.
func TestComicTrackMergeTakesTheHighestTrack(t *testing.T) {
	docs := []laneDocument{
		{Lane: laneMod, Address: "https://example.invalid/mods.json", Position: 3, Rows: []subscription.Row{
			trackRow("mod_a", "1.0.0", subscription.StatusNew),
			trackRow("shared", "0.9.0", subscription.StatusNew),
		}},
		{Lane: laneExtended, Address: "https://example.invalid/extended.json", Position: 2, Rows: []subscription.Row{
			trackRow("ext_a", "1.0.0", subscription.StatusNew),
			trackRow("shared", "1.0.0", subscription.StatusNew),
		}},
		{Lane: laneMain, Address: "https://example.invalid/index.json", Position: 1, Rows: []subscription.Row{
			trackRow("main_a", "1.0.0", subscription.StatusNew),
			trackRow("shared", "2.0.0", subscription.StatusNew),
		}},
	}
	rows := mergeTracks(docs)
	wantOrder := []string{"main_a", "shared", "ext_a", "mod_a"}
	if len(rows) != len(wantOrder) {
		t.Fatalf("merged %d rows (%+v), want %d", len(rows), rows, len(wantOrder))
	}
	for i, key := range wantOrder {
		if rows[i].Key != key {
			t.Fatalf("row %d is %q, want %q (rows: %+v)", i, rows[i].Key, key, rows)
		}
	}
	shared, ok := mergedRow(rows, "shared")
	if !ok {
		t.Fatal("shared survived no track")
	}
	if shared.Lane != laneMain || shared.Version != "2.0.0" || shared.IndexURL != "https://example.invalid/index.json" {
		t.Fatalf("shared = lane %v v%s from %s, want main v2.0.0", shared.Lane, shared.Version, shared.IndexURL)
	}
	// Every row remembers the address of the track it came from, so an install
	// records the right origin and the next read compares the right document.
	if ext, _ := mergedRow(rows, "ext_a"); ext.IndexURL != "https://example.invalid/extended.json" {
		t.Fatalf("ext_a came from %q", ext.IndexURL)
	}
	if mod, _ := mergedRow(rows, "mod_a"); mod.IndexURL != "https://example.invalid/mods.json" {
		t.Fatalf("mod_a came from %q", mod.IndexURL)
	}
}

// A new listing starts with everything checked except the MOD track, and a
// self-hosted entry is never in the set: its address is an example instance.
func TestComicTrackPreselectionLeavesModAndSelfHostedUnchecked(t *testing.T) {
	selfHosted := trackRow("self", "1.0.0", subscription.StatusNew)
	selfHosted.SelfHosted = true
	rows := []comicTrackRow{
		{Row: trackRow("main_new", "1.0.0", subscription.StatusNew), Lane: laneMain},
		{Row: selfHosted, Lane: laneMain},
		{Row: trackRow("main_installed", "1.0.0", subscription.StatusInstalled), Lane: laneMain},
		{Row: trackRow("main_too_new", "9.0.0", subscription.StatusTooNew), Lane: laneMain},
		{Row: trackRow("ext_new", "1.0.0", subscription.StatusNew), Lane: laneExtended},
		{Row: trackRow("mod_new", "1.0.0", subscription.StatusNew), Lane: laneMod},
	}
	selected := preselectedKeys(rows)
	if !selected["main_new"] || !selected["ext_new"] {
		t.Fatalf("selected = %v, want main and extended entries", selected)
	}
	for _, key := range []string{"mod_new", "self", "main_installed", "main_too_new"} {
		if selected[key] {
			t.Fatalf("selected = %v, but %s is checked", selected, key)
		}
	}
	// A MOD row can still be ticked by hand: opt-in means unchecked, not
	// unselectable.
	if !(comicTrackRow{Row: trackRow("mod_new", "1.0.0", subscription.StatusNew), Lane: laneMod}).selectable() {
		t.Fatal("a MOD row is not selectable at all")
	}
	if (comicTrackRow{Row: selfHosted, Lane: laneMain}).selectable() {
		t.Fatal("a self-hosted row is selectable for a batch install")
	}
}

// One address that cannot be read costs its own track only: the other two still
// list, and the problem says which document it was.
func TestComicTrackOneBrokenDocumentLeavesTheOthers(t *testing.T) {
	skipped := []subscription.Problem{
		{Index: 1, Key: "bad_key", Reason: "key is missing"},
	}
	read := func(ctx context.Context, address string) ([]subscription.Row, []subscription.Problem, error) {
		switch address {
		case "https://example.invalid/index.json":
			return []subscription.Row{
				trackRow("main_a", "1.0.0", subscription.StatusNew),
				trackRow("main_b", "1.0.0", subscription.StatusNew),
			}, skipped, nil
		case "https://example.invalid/mods.json":
			return []subscription.Row{trackRow("mod_a", "1.0.0", subscription.StatusNew)}, nil, nil
		default:
			return nil, nil, context.DeadlineExceeded
		}
	}
	addresses := [laneCount]string{
		laneMain:     "https://example.invalid/index.json",
		laneExtended: "https://example.invalid/extended.json",
		laneMod:      "https://example.invalid/mods.json",
	}
	rows, docs, problems := readTracks(context.Background(), addresses, read)
	if len(rows) != 3 {
		t.Fatalf("merged rows = %+v, want the two main entries and the MOD one", rows)
	}
	for _, key := range []string{"main_a", "main_b", "mod_a"} {
		if _, ok := mergedRow(rows, key); !ok {
			t.Fatalf("%s is missing from %+v", key, rows)
		}
	}
	extended, ok := trackOf(docs, laneExtended)
	if !ok || extended.Failure == "" || extended.Position != 2 {
		t.Fatalf("extended document = %+v, want a failure at position 2", extended)
	}
	if extended.Address != "https://example.invalid/extended.json" {
		t.Fatalf("extended address = %q", extended.Address)
	}
	joined := strings.Join(problems, "\n")
	for _, want := range []string{
		"第 2 份（扩展）整份没能读取",
		"第 1 份（主订阅）、第 2 项(bad_key)：key is missing",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("problems = %q, want it to hold %q", joined, want)
		}
	}
}

// The whole path on checked-in fixtures: three documents, a key two of them
// share, one self-hosted entry, a real Core and a real install. It reads like
// the manager does, installs what a fresh listing preselects, then checks the
// statuses the next read reports.
func TestComicSubscriptionFixtureFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	server := httptest.NewServer(http.FileServer(http.Dir("testdata/subscriptions")))
	defer server.Close()

	c, err := core.Open(core.Options{
		DataDir:    filepath.Join(t.TempDir(), "data"),
		AppVersion: sourceapi.Level,
		Locale:     "zh_CN",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	a := &App{core: c, lib: library.New(c)}
	a.manage.indexTracks = [laneCount]string{
		laneMain:     server.URL + "/index.json",
		laneExtended: server.URL + "/extended.json",
		laneMod:      server.URL + "/mods.json",
	}
	a.manage.tracksSeeded = true

	rows, docs, problems := a.readTracksNow(ctx, a.indexAddresses())
	if len(problems) > 0 {
		t.Fatalf("the fixtures should read cleanly: %v", problems)
	}
	for lane, want := range map[subscriptionLane]int{laneMain: 3, laneExtended: 2, laneMod: 2} {
		doc, ok := trackOf(docs, lane)
		if !ok {
			t.Fatalf("track %v is missing from %+v", lane, docs)
		}
		if doc.Failure != "" || len(doc.Rows) != want {
			t.Fatalf("track %v = %d rows, failure %q; want %d", lane, len(doc.Rows), doc.Failure, want)
		}
	}
	if len(rows) != 6 {
		t.Fatalf("merged %d rows, want 6 (3 main + 1 shared-less extended + 2 MOD): %+v", len(rows), rows)
	}
	shared, ok := mergedRow(rows, "shared")
	if !ok || shared.Lane != laneMain || shared.Version != "2.0.0" {
		t.Fatalf("shared = %+v, want the main track's 2.0.0", shared)
	}
	self, ok := mergedRow(rows, "mod_self")
	if !ok {
		t.Fatal("the self-hosted MOD entry is not listed")
	}
	if !self.SelfHosted || self.Lane != laneMod || self.selectable() {
		t.Fatalf("self-hosted row = %+v, want a MOD row that is not selectable", self)
	}

	selected := preselectedKeys(rows)
	for _, key := range []string{"main_a", "main_b", "shared", "ext_a"} {
		if !selected[key] {
			t.Fatalf("selected = %v, want %s", selected, key)
		}
	}
	for _, key := range []string{"mod_a", "mod_self"} {
		if selected[key] {
			t.Fatalf("selected = %v, but %s is checked", selected, key)
		}
	}

	// What 安装所选 does, one row at a time, through the persisted install path.
	for _, row := range rows {
		if !selected[row.Key] {
			continue
		}
		if _, err := a.lib.InstallEntry(ctx, row.Entry, row.IndexURL); err != nil {
			t.Fatalf("install %s: %v", row.Key, err)
		}
	}
	if got := len(a.lib.ComicSources()); got != 4 {
		t.Fatalf("installed %d sources, want 4", got)
	}

	rows, _, _ = a.readTracksNow(ctx, a.indexAddresses())
	for _, key := range []string{"main_a", "main_b", "shared", "ext_a"} {
		row, ok := mergedRow(rows, key)
		if !ok || row.Status != subscription.StatusInstalled {
			t.Fatalf("%s after the batch = %+v, want installed", key, row)
		}
	}
	for _, key := range []string{"mod_a", "mod_self"} {
		row, ok := mergedRow(rows, key)
		if !ok || row.Status != subscription.StatusNew {
			t.Fatalf("%s after the batch = %+v, want still new", key, row)
		}
	}

	// A self-hosted entry is installed by hand: the same row, one at a time.
	self, _ = mergedRow(rows, "mod_self")
	if _, err := a.lib.InstallEntry(ctx, self.Entry, self.IndexURL); err != nil {
		t.Fatalf("manual install of %s: %v", self.Key, err)
	}
	rows, _, _ = a.readTracksNow(ctx, a.indexAddresses())
	self, _ = mergedRow(rows, "mod_self")
	if self.Status != subscription.StatusInstalled {
		t.Fatalf("%s after the manual install = %+v, want installed", self.Key, self)
	}
}

// The fixture path with one address replaced by a document that cannot be read:
// the other two tracks still list through the real fetch and parse.
func TestComicSubscriptionFixtureFlowWithABrokenTrack(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	server := httptest.NewServer(http.FileServer(http.Dir("testdata/subscriptions")))
	defer server.Close()
	c, err := core.Open(core.Options{
		DataDir:    filepath.Join(t.TempDir(), "data"),
		AppVersion: sourceapi.Level,
		Locale:     "zh_CN",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	a := &App{core: c, lib: library.New(c)}
	a.manage.indexTracks = [laneCount]string{
		laneMain:     server.URL + "/index.json",
		laneExtended: server.URL + "/broken.json",
		laneMod:      server.URL + "/mods.json",
	}
	a.manage.tracksSeeded = true

	rows, docs, problems := a.readTracksNow(ctx, a.indexAddresses())
	if len(rows) != 5 {
		t.Fatalf("merged %d rows with the extended track broken, want 5: %+v", len(rows), rows)
	}
	if _, ok := mergedRow(rows, "ext_a"); ok {
		t.Fatal("a row from the broken document was listed")
	}
	extended, _ := trackOf(docs, laneExtended)
	if extended.Failure == "" {
		t.Fatal("the broken extended document was not reported")
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "第 2 份（扩展）整份没能读取") {
		t.Fatalf("problems = %v, want the extended document named as the second", problems)
	}

	// One skipped entry is a problem of that entry, and the rest of the same
	// document still lists.
	a.manage.indexTracks[laneExtended] = server.URL + "/skipped.json"
	rows, _, problems = a.readTracksNow(ctx, a.indexAddresses())
	if _, ok := mergedRow(rows, "good_entry"); !ok {
		t.Fatalf("the good entry of a document with a skipped one is missing: %+v", rows)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "第 2 份（扩展）、第 2 项") {
		t.Fatalf("problems = %v, want the skipped entry named under the second document", problems)
	}
}
