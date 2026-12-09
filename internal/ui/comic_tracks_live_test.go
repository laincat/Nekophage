package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/laincat/nekophage/internal/core"
	"github.com/laincat/nekophage/internal/sourceapi"
	"github.com/laincat/veneracat-core/gohost/library"
)

// TestLiveComicTracks reads the three published addresses and lists what each
// one holds, then checks the merge on the real documents. It needs the network
// and is skipped unless NK_COMIC_TRACKS names up to three addresses in track
// order (main, extended, MOD):
//
//	NK_COMIC_TRACKS=https://github.com/laincat/vensrc/releases/latest/download/index.json,\
//
// https://github.com/laincat/vensrc/releases/latest/download/extended.json,\
//
//	https://github.com/laincat/vensrc/releases/latest/download/mods.json \
//		NK_COMIC_SELFHOSTED_KEY=lanraragi go test -run TestLiveComicTracks -v ./internal/ui
//
// The counts are logged rather than asserted: a publication changes what it
// lists, and a test that pins today's number would fail for the wrong reason.
// What it does insist on is that every address named was read, that no document
// failed as a whole, and that the self-hosted key is listed with its flag.
func TestLiveComicTracks(t *testing.T) {
	spec := strings.TrimSpace(os.Getenv("NK_COMIC_TRACKS"))
	if spec == "" {
		t.Skip("set NK_COMIC_TRACKS to run against real subscription addresses")
	}
	addresses := strings.Split(spec, ",")
	if len(addresses) > int(laneCount) {
		t.Fatalf("NK_COMIC_TRACKS names %d addresses, at most %d are read", len(addresses), laneCount)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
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
	for lane, address := range addresses {
		a.manage.indexTracks[subscriptionLaneIndex(lane)] = strings.TrimSpace(address)
	}
	a.manage.tracksSeeded = true

	rows, docs, problems := a.readTracksNow(ctx, a.indexAddresses())
	for _, doc := range docs {
		if doc.Failure != "" {
			t.Errorf("第 %d 份（%s）%s 整份没能读取：%s", doc.Position, doc.Lane.title(), doc.Address, doc.Failure)
			continue
		}
		t.Logf("第 %d 份（%s）：%d 条 · %s", doc.Position, doc.Lane.title(), len(doc.Rows), doc.Address)
	}
	for _, problem := range problems {
		t.Logf("problem: %s", problem)
	}
	if len(docs) != len(addresses) {
		t.Fatalf("read %d documents, want %d", len(docs), len(addresses))
	}
	t.Logf("合并后 %d 条：%s", len(rows), trackSummary(docs))
	seen := map[string]bool{}
	for _, row := range rows {
		if seen[row.Key] {
			t.Fatalf("%s is listed twice after merging", row.Key)
		}
		seen[row.Key] = true
		t.Logf("  %-24s v%-10s %-9s lane=%-8s selfHosted=%v", row.Key, row.Version, row.Status, row.Lane.title(), row.SelfHosted)
	}
	if key := strings.TrimSpace(os.Getenv("NK_COMIC_SELFHOSTED_KEY")); key != "" {
		row, ok := mergedRow(rows, key)
		if !ok {
			t.Fatalf("%q is not listed by any of the three addresses", key)
		}
		if !row.SelfHosted {
			t.Fatalf("%s is listed without its selfHosted flag", key)
		}
		t.Logf("%s is listed with the selfHosted flag from %s", key, row.Lane.title())
	}
}

// subscriptionLaneIndex maps a position in the address list to its track.
func subscriptionLaneIndex(i int) subscriptionLane {
	switch i {
	case 1:
		return laneExtended
	case 2:
		return laneMod
	}
	return laneMain
}
