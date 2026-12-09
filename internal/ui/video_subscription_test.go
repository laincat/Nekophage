package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/laincat/nekophage/internal/core"
	"github.com/laincat/nekophage/internal/sourceapi"
	"github.com/laincat/nekophage/internal/videoindex"
	"github.com/laincat/veneracat-core/gohost/library"
	"github.com/laincat/veneracat-core/plugin"
	"github.com/laincat/veneracat-core/subscription"
)

// A video source installed from a vcvideo subscription has to reach the list the
// video window picks from and must not appear in the manga list: both lists read
// the same registry, so only the type separates them.
func TestVideoSubscriptionFillsTheVideoListOnly(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	server := httptest.NewServer(http.FileServer(http.Dir("../videoindex/testdata")))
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
	a.refreshSources()

	idx, rows, err := videoindex.Read(ctx, c, server.URL+"/vcvideo.json", a.lib.Sources())
	if err != nil {
		t.Fatalf("read video index: %v", err)
	}
	if len(rows) == 0 || idx.Name == "" {
		t.Fatalf("index = %+v, rows = %+v", idx, rows)
	}
	rec, err := videoindex.Install(ctx, c, a.lib, rows[0])
	if err != nil {
		t.Fatalf("install fixture_video: %v", err)
	}
	if rec.Type != plugin.TypeVideoJS {
		t.Fatalf("installed type = %q, want video", rec.Type)
	}

	// The manga window's list is rebuilt from the library, and the source must
	// not be in it.
	a.refreshSources()
	if len(a.sources) != 0 {
		t.Fatalf("the manga list holds %+v", a.sources)
	}
	if got := a.lib.ComicSources(); len(got) != 0 {
		t.Fatalf("ComicSources = %+v", got)
	}

	// The video window builds its picker from videoSources(); the installed
	// source must be there, enabled, and selectable.
	videos := a.videoSources()
	if len(videos) != 1 || videos[0].Key != rec.Key || videos[0].Type != plugin.TypeVideoJS || !videos[0].Enabled {
		t.Fatalf("video sources = %+v", videos)
	}
	a.mu.Lock()
	a.selectVideoSourceLocked(videos[0].Key)
	picked := a.video.key
	a.mu.Unlock()
	if picked != rec.Key {
		t.Fatalf("selected video source = %q, want %q", picked, rec.Key)
	}

	// The subscription row turns into an installed row without another download.
	m := &manageState{videoRows: rows}
	m.markVideoInstalled(rec)
	for _, row := range m.videoRows {
		if row.Plugin.Key == rec.Key {
			if row.Status != subscription.StatusInstalled || row.InstalledVersion != rec.Version {
				t.Fatalf("row after install = %+v", row)
			}
		}
	}
	if got := videoInstallableCount(m.videoRows); got != 2 {
		t.Fatalf("installable rows after one install = %d, want 2", got)
	}
}
