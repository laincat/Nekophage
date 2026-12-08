package sourceapi_test

// The client's source API level is a claim, and these tests hold the claim to
// what this client actually does: a source gated on the level installs, the app
// version a source reads is the level, chapters keep the order the source
// returned, a gallery without chapters reads through a null episode id, and a
// source gated one patch below the level is still refused.

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/laincat/nekophage/internal/core"
	"github.com/laincat/nekophage/internal/sourceapi"
	"github.com/laincat/veneracat-core/subscription"
)

// fixtures are offline: they answer from the script itself, so a failure here
// is the host's and not the network's.
const orderedFixture = `
class LevelProbe extends ComicSource {
    name = "Level Probe"
    key = "level_probe"
    version = "1.0.0"
    minAppVersion = "1.17.0"
    url = "https://example.invalid/level_probe.js"
    search = { optionList: [], load: async () => ({ comics: [], maxPage: 1 }) }
    comic = {
        loadInfo: async id => ({
            title: id + "@" + APP.version,
            cover: "https://example.invalid/cover.png",
            tags: { author: ["Probe"] },
            chapters: { "ep_1": "第一话", "ep_2": "第二话", "ep_10": "第十话" },
            updateTime: "2026-12-01"
        }),
        loadEp: async (id, epId) => ({ images: ["https://example.invalid/" + id + "/" + epId + "/1.png"] })
    }
}
`

const galleryFixture = `
class GalleryProbe extends ComicSource {
    name = "Gallery Probe"
    key = "gallery_probe"
    version = "1.0.0"
    minAppVersion = "1.17.0"
    url = "https://example.invalid/gallery_probe.js"
    search = { optionList: [], load: async () => ({ comics: [], maxPage: 1 }) }
    comic = {
        loadInfo: async id => ({
            title: id,
            cover: "https://example.invalid/cover.png",
            tags: {},
            chapters: null
        }),
        loadEp: async (id, epId) => ({ images: ["https://example.invalid/" + id + "/" + epId + "/1.png"] })
    }
}
`

func entry(key, name, minAppVersion string) subscription.Entry {
	return subscription.Entry{
		Name: name, Key: key, Version: "1.0.0", FileName: key + ".js",
		URL: "https://example.invalid/" + key + ".js", MinAppVersion: minAppVersion,
	}
}

func open(t *testing.T, level string) *core.Core {
	t.Helper()
	c, err := core.Open(core.Options{DataDir: filepath.Join(t.TempDir(), "d"), AppVersion: level, Locale: "zh_CN"})
	if err != nil {
		t.Fatalf("open at %s: %v", level, err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// TestLevelIsTheGateSourcesCompareWith pins the number to the one the three
// 1.17.0 photo sources declare, so a later edit cannot quietly move it.
func TestLevelIsTheGateSourcesCompareWith(t *testing.T) {
	if sourceapi.Level != "1.17.0" {
		t.Fatalf("level = %q, want 1.17.0", sourceapi.Level)
	}
}

// TestGatedSourceInstallsAtLevel is the gate itself: the same script and entry
// install at the client's level and are refused one patch below it.
func TestGatedSourceInstallsAtLevel(t *testing.T) {
	ctx := context.Background()
	e := entry("level_probe", "Level Probe", sourceapi.Level)
	c := open(t, "")
	if _, err := c.InstallComicEntry(ctx, e, orderedFixture, "https://example.invalid/index.json"); err != nil {
		t.Fatalf("install at %s: %v", sourceapi.Level, err)
	}

	older := open(t, "1.16.0")
	_, err := older.InstallComicEntry(ctx, e, orderedFixture, "https://example.invalid/index.json")
	if err == nil {
		t.Fatal("install at 1.16.0 succeeded; the minAppVersion gate did not refuse it")
	}
	if !strings.Contains(err.Error(), "minAppVersion 1.17.0") && !strings.Contains(err.Error(), "1.17.0") {
		t.Fatalf("refusal did not name the requirement: %v", err)
	}
}

// TestAppVersionIsTheLevel is what a source branches on: APP.version has to be
// the same number its minAppVersion was compared with.
func TestAppVersionIsTheLevel(t *testing.T) {
	ctx := context.Background()
	c := open(t, "")
	if _, err := c.InstallComicEntry(ctx, entry("level_probe", "Level Probe", sourceapi.Level),
		orderedFixture, "https://example.invalid/index.json"); err != nil {
		t.Fatalf("install: %v", err)
	}
	d, err := c.Details(ctx, "level_probe", "probe")
	if err != nil {
		t.Fatalf("details: %v", err)
	}
	seen := strings.TrimPrefix(d.Title, "probe@")
	if seen != sourceapi.Level {
		t.Fatalf("source saw APP.version %q, client reports %q", seen, sourceapi.Level)
	}
}

// TestChapterOrderSurvivesTheHost covers the ordering rule 1.17.0 writes down
// and its reader relies on: the source's key order is reading order, and the
// host must not re-sort it — numerically or otherwise.
func TestChapterOrderSurvivesTheHost(t *testing.T) {
	ctx := context.Background()
	c := open(t, "")
	if _, err := c.InstallComicEntry(ctx, entry("level_probe", "Level Probe", sourceapi.Level),
		orderedFixture, "https://example.invalid/index.json"); err != nil {
		t.Fatalf("install: %v", err)
	}
	d, err := c.Details(ctx, "level_probe", "probe")
	if err != nil {
		t.Fatalf("details: %v", err)
	}
	var got []string
	for _, ch := range d.Chapters {
		got = append(got, ch.ID)
	}
	want := []string{"ep_1", "ep_2", "ep_10"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("chapter order = %v, want %v", got, want)
	}
}

// TestGalleryReadsThroughANullEpisodeId covers `chapters: null`: two of the
// three 1.17.0 sources are galleries and read this way.
func TestGalleryReadsThroughANullEpisodeId(t *testing.T) {
	ctx := context.Background()
	c := open(t, "")
	if _, err := c.InstallComicEntry(ctx, entry("gallery_probe", "Gallery Probe", sourceapi.Level),
		galleryFixture, "https://example.invalid/index.json"); err != nil {
		t.Fatalf("install: %v", err)
	}
	d, err := c.Details(ctx, "gallery_probe", "album")
	if err != nil {
		t.Fatalf("details: %v", err)
	}
	if len(d.Chapters) != 0 {
		t.Fatalf("gallery declared %d chapters, want none", len(d.Chapters))
	}
	images, err := c.ChapterImages(ctx, "gallery_probe", "album", "")
	if err != nil {
		t.Fatalf("chapter: %v", err)
	}
	if len(images) != 1 || images[0] != "https://example.invalid/album/null/1.png" {
		t.Fatalf("images = %v, want the null episode id the source saw", images)
	}
}
