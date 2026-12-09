package ui

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/laincat/nekophage/internal/core"
	"github.com/laincat/nekophage/internal/sourceapi"
	"github.com/laincat/nekophage/internal/videoindex"
	"github.com/laincat/veneracat-core/gohost/library"
	"github.com/laincat/veneracat-core/plugin"
)

// TestLiveVideoSubscription installs one real source from the published
// vcvideo.json and checks it lands in the video list, stays out of the manga
// list, and survives a restart. It needs the network and is skipped unless
// NK_VCVIDEO_INDEX names an index:
//
//	NK_VCVIDEO_INDEX=https://raw.githubusercontent.com/laincat/VeneraCat-Sources/main/compat/vcvideo.json \
//	NK_VCVIDEO_KEY=agedm go test -run TestLiveVideoSubscription -v ./internal/ui
func TestLiveVideoSubscription(t *testing.T) {
	indexURL := os.Getenv("NK_VCVIDEO_INDEX")
	if indexURL == "" {
		t.Skip("set NK_VCVIDEO_INDEX to run against a real video subscription")
	}
	key := os.Getenv("NK_VCVIDEO_KEY")
	if key == "" {
		key = "agedm"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	dir := filepath.Join(t.TempDir(), "data")

	c, err := core.Open(core.Options{DataDir: dir, AppVersion: sourceapi.Level, Locale: "zh_CN"})
	if err != nil {
		t.Fatal(err)
	}
	lib := library.New(c)
	a := &App{core: c, lib: lib}

	idx, rows, err := videoindex.Read(ctx, c, indexURL, lib.Sources())
	if err != nil {
		c.Close()
		t.Fatalf("read %s: %v", indexURL, err)
	}
	t.Logf("index %q: %d entries", idx.Name, len(rows))
	var target videoindex.Row
	found := false
	for _, row := range rows {
		t.Logf("  %-10s %-20s v%-8s %-9s bytes=%d problem=%q",
			row.Plugin.Key, row.Plugin.Name, row.Plugin.Version, row.Status, row.Bytes, row.Problem)
		if row.Plugin.Key == key {
			target, found = row, true
		}
	}
	if !found {
		c.Close()
		t.Fatalf("index %s does not list %q", indexURL, key)
	}
	if target.Problem != "" {
		c.Close()
		t.Fatalf("%s cannot be installed: %s", key, target.Problem)
	}

	rec, err := videoindex.Install(ctx, c, lib, target)
	if err != nil {
		c.Close()
		t.Fatalf("install %s: %v", key, err)
	}
	t.Logf("installed %s (%s) v%s as %s", rec.Name, rec.Key, rec.Version, rec.Type)
	if rec.Type != plugin.TypeVideoJS {
		c.Close()
		t.Fatalf("%s installed as %q, want %q", key, rec.Type, plugin.TypeVideoJS)
	}

	a.refreshSources()
	if len(a.sources) != 0 {
		c.Close()
		t.Fatalf("the manga list holds the video source: %+v", a.sources)
	}
	videos := a.videoSources()
	picked := ""
	for _, v := range videos {
		if v.Key == key {
			picked = v.Key
		}
	}
	if picked == "" {
		c.Close()
		t.Fatalf("%s is not in the video list: %+v", key, videos)
	}
	a.mu.Lock()
	a.selectVideoSourceLocked(picked)
	selected := a.video.key
	a.mu.Unlock()
	if selected != key {
		c.Close()
		t.Fatalf("the video window selected %q, want %q", selected, key)
	}
	t.Logf("%s is in the video list and selected as %q", key, selected)
	if err := c.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	// Reopen the same data directory: an install that did not reach the records
	// store would be gone here even though the first window listed it.
	reopened, err := core.Open(core.Options{DataDir: dir, AppVersion: sourceapi.Level, Locale: "zh_CN"})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restored := library.New(reopened)
	failed, err := restored.Restore(ctx)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if len(failed) > 0 {
		t.Fatalf("sources did not restore: %+v", failed)
	}
	b := &App{core: reopened, lib: restored}
	b.refreshSources()
	found = false
	for _, v := range b.videoSources() {
		if v.Key == key && v.Type == plugin.TypeVideoJS {
			found = true
		}
	}
	if !found {
		t.Fatalf("%s is gone from the video list after a restart", key)
	}
	if len(b.sources) != 0 {
		t.Fatalf("the manga list holds the restored video source: %+v", b.sources)
	}
	t.Logf("%s is still a video source after reopening the data directory", key)
}
