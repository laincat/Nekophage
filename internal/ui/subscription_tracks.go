package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/laincat/veneracat-core/subscription"
)

// A comic publication may split its sources into tracks: a curated main list, a
// wider extended list, and third-party maintained replacements published as MOD
// entries. The manager takes one address per track, reads each of them on its
// own, and merges what came back, so a broken document costs its own track and
// not the other two.
//
// Which publication fills the three addresses is the user's choice; only the
// order is fixed here.
type subscriptionLane int

const (
	laneMain subscriptionLane = iota
	laneExtended
	laneMod
	laneCount
)

// lanes is the reading order, which is also the priority order: a key listed in
// more than one track is taken from the first track that lists it.
var lanes = [laneCount]subscriptionLane{laneMain, laneExtended, laneMod}

func (l subscriptionLane) key() string {
	switch l {
	case laneMain:
		return "main"
	case laneExtended:
		return "extended"
	case laneMod:
		return "mod"
	}
	return "main"
}

func (l subscriptionLane) title() string {
	switch l {
	case laneExtended:
		return "扩展"
	case laneMod:
		return "MOD"
	}
	return "主订阅"
}

// optIn marks the tracks whose entries start unchecked. A MOD entry is somebody
// else's replacement of a source, so it is installed on purpose.
func (l subscriptionLane) optIn() bool { return l == laneMod }

// exampleFile is the file name a track's address usually ends with, shown in an
// empty field.
func (l subscriptionLane) exampleFile() string {
	switch l {
	case laneExtended:
		return "extended.json"
	case laneMod:
		return "mods.json"
	}
	return "index.json"
}

// laneDocument is what one address yielded: the rows it listed, the entries it
// skipped, or why the whole document could not be read. A document that failed
// has no rows and a Failure, and the other tracks are listed as usual.
type laneDocument struct {
	Lane    subscriptionLane
	Address string
	// Position is the track's place among the three, numbered from one, so a
	// message can say 第 2 份（扩展）even when another track was left empty.
	Position int
	Rows     []subscription.Row
	Problems []subscription.Problem
	Failure  string
}

// comicTrackRow is a row of the merged list and the track it survived from.
// IndexURL is that track's address: an install records where it came from, and
// a later read compares against the same document.
type comicTrackRow struct {
	subscription.Row
	Lane     subscriptionLane
	IndexURL string
}

// installable is a row with a script to fetch and a reason to fetch it.
func (r comicTrackRow) installable() bool {
	return r.Status == subscription.StatusNew || r.Status == subscription.StatusUpdate
}

// selectable is a row a batch install may offer. A self-hosted source never is:
// the address in the index is one example instance, so only a user who knows
// their own adds it, by hand.
func (r comicTrackRow) selectable() bool { return r.installable() && !r.SelfHosted }

// preselected is what a freshly read list starts checked: everything
// selectable except the MOD track.
func (r comicTrackRow) preselected() bool { return r.selectable() && !r.Lane.optIn() }

// laneRead fetches and parses one address. It is a parameter of readTracks so
// the merge and the failure reporting can be tested with no network.
type laneRead func(ctx context.Context, address string) (rows []subscription.Row, problems []subscription.Problem, err error)

// readTracks reads every filled address in track order and merges the result.
// Each address is read on its own: a document that cannot be fetched or parsed
// is recorded under its own number and the others still list.
func readTracks(ctx context.Context, addresses [laneCount]string, read laneRead) ([]comicTrackRow, []laneDocument, []string) {
	docs := make([]laneDocument, 0, laneCount)
	for _, lane := range lanes {
		address := strings.TrimSpace(addresses[lane])
		if address == "" {
			continue
		}
		doc := laneDocument{Lane: lane, Address: address, Position: int(lane) + 1}
		rows, problems, err := read(ctx, address)
		if err != nil {
			doc.Failure = err.Error()
		} else {
			doc.Rows, doc.Problems = rows, problems
		}
		docs = append(docs, doc)
	}
	return mergeTracks(docs), docs, trackProblems(docs)
}

// mergeTracks keeps one row per key, taken from the highest track that lists it:
// main over extended over MOD. Rows keep the order of the document they came
// from, and the tracks are stacked in that order.
func mergeTracks(docs []laneDocument) []comicTrackRow {
	rows := make([]comicTrackRow, 0, len(docs)*8)
	seen := map[string]bool{}
	for _, lane := range lanes {
		for _, doc := range docs {
			if doc.Lane != lane || doc.Failure != "" {
				continue
			}
			for _, row := range doc.Rows {
				if seen[row.Key] {
					continue
				}
				seen[row.Key] = true
				rows = append(rows, comicTrackRow{Row: row, Lane: lane, IndexURL: doc.Address})
			}
		}
	}
	return rows
}

// preselectedKeys is the set a loaded list starts checked with. Returned rather
// than kept on the rows so a reload can seed the check boxes in one place.
func preselectedKeys(rows []comicTrackRow) map[string]bool {
	keys := map[string]bool{}
	for _, row := range rows {
		if row.preselected() {
			keys[row.Key] = true
		}
	}
	return keys
}

// trackProblems names the document a problem belongs to: 第 1 份（主订阅）for a
// whole document that could not be read, and 第 3 份（MOD）、第 2 项(key) for one
// entry that was skipped.
func trackProblems(docs []laneDocument) []string {
	lines := make([]string, 0, len(docs))
	for _, doc := range docs {
		where := fmt.Sprintf("第 %d 份（%s）", doc.Position, doc.Lane.title())
		if doc.Failure != "" {
			lines = append(lines, where+"整份没能读取："+doc.Failure)
			continue
		}
		for _, p := range doc.Problems {
			line := fmt.Sprintf("%s、第 %d 项", where, p.Index+1)
			if p.Key != "" {
				line += "(" + p.Key + ")"
			}
			lines = append(lines, line+"："+p.Reason)
		}
	}
	return lines
}

// trackSummary says what each filled track listed, before merging: the counts a
// user compares with what the publication says it publishes.
func trackSummary(docs []laneDocument) string {
	if len(docs) == 0 {
		return ""
	}
	parts := make([]string, 0, len(docs))
	for _, doc := range docs {
		if doc.Failure != "" {
			parts = append(parts, doc.Lane.title()+" 读不出来")
			continue
		}
		parts = append(parts, fmt.Sprintf("%s %d 个", doc.Lane.title(), len(doc.Rows)))
	}
	return strings.Join(parts, " · ")
}

// readTracksNow reads the given addresses on the calling goroutine, through the
// library's index reader: Core fetches, parses and compares each document with
// the installed sources. The addresses are passed in rather than read here, so
// a background read never races what the user is typing.
func (a *App) readTracksNow(ctx context.Context, addresses [laneCount]string) ([]comicTrackRow, []laneDocument, []string) {
	read := func(ctx context.Context, address string) ([]subscription.Row, []subscription.Problem, error) {
		idx, rows, err := a.lib.Index(ctx, address)
		if err != nil {
			return nil, nil, err
		}
		return rows, idx.Problems, nil
	}
	return readTracks(ctx, addresses, read)
}

// indexAddresses is what a read is given: the addresses as typed, with a fresh
// manager seeded from the defaults first. Called on the window's goroutine.
func (a *App) indexAddresses() [laneCount]string {
	a.seedIndexTracks()
	return a.manage.indexTracks
}

// seedIndexTracks fills an untouched manager with the three addresses a fresh
// start offers. It runs once per manager, not once per frame: a track the user
// cleared has to stay empty.
func (a *App) seedIndexTracks() {
	if a.manage.tracksSeeded {
		return
	}
	a.manage.indexTracks = a.defaultIndexes
	a.manage.tracksSeeded = true
}

// ComicTracksForCheck is the manager's comic list as one line, for a probe: what
// each track contributed, how many rows survived the merge, what a batch install
// would take now, and which rows are self-hosted. It reads the fields the window
// draws, so a list that renders empty says so here too.
func (a *App) ComicTracksForCheck() string {
	m := &a.manage
	per := map[subscriptionLane]int{}
	self := make([]string, 0, 2)
	for _, row := range m.comicRows {
		per[row.Lane]++
		if row.SelfHosted {
			self = append(self, row.Key)
		}
	}
	counts := make([]string, 0, laneCount)
	for _, lane := range lanes {
		counts = append(counts, fmt.Sprintf("%s=%d", lane.title(), per[lane]))
	}
	return fmt.Sprintf("merged=%d %s selected=%d selfHosted=%s problems=%d busy=%q",
		len(m.comicRows), strings.Join(counts, " "), a.selectedComicCount(),
		strings.Join(self, ","), len(m.comicProblems), m.busy)
}
