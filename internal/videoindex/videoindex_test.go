package videoindex

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/laincat/nekophage/internal/core"
	"github.com/laincat/nekophage/internal/sourceapi"
	"github.com/laincat/veneracat-core/gohost/library"
	"github.com/laincat/veneracat-core/plugin"
	"github.com/laincat/veneracat-core/subscription"
)

// The fixture is the repository's own vcvideo sample: two entries plus one the
// index cannot vouch for. It is served over HTTP so the download, the checks and
// the registry install all run the way they do in the app.
func fixtureServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.FileServer(http.Dir("testdata")))
	t.Cleanup(server.Close)
	return server
}

func openLibrary(t *testing.T) (*core.Core, *library.Library) {
	t.Helper()
	c, err := core.Open(core.Options{
		DataDir:    filepath.Join(t.TempDir(), "data"),
		AppVersion: sourceapi.Level,
		Locale:     "zh_CN",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c, library.New(c)
}

func TestFixtureListsEntriesInDocumentOrder(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, lib := openLibrary(t)
	server := fixtureServer(t)

	idx, rows, err := Read(ctx, c, server.URL+"/vcvideo.json", lib.Sources())
	if err != nil {
		t.Fatalf("read fixture index: %v", err)
	}
	if idx.Schema != subscription.SchemaID || idx.Name == "" {
		t.Fatalf("index = %+v", idx)
	}
	want := []struct {
		key, name, version string
		bytes              int64
	}{
		{"fixture_video", "Fixture video", "1.0.0", 420},
		{"fixture_bad_sha", "Fixture bad sha", "1.0.0", 266},
		{"fixture_bad_bytes", "Fixture bad bytes", "1.0.0", 273},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %d, want %d", len(rows), len(want))
	}
	for i, w := range want {
		r := rows[i]
		if r.Plugin.Key != w.key || r.Plugin.Name != w.name || r.Plugin.Version != w.version {
			t.Fatalf("row %d = %s/%s/%s, want %s/%s/%s", i,
				r.Plugin.Key, r.Plugin.Name, r.Plugin.Version, w.key, w.name, w.version)
		}
		if r.Status != subscription.StatusNew {
			t.Fatalf("row %d status = %q, want new", i, r.Status)
		}
		if r.Kind != plugin.TypeVideoJS {
			t.Fatalf("row %d kind = %q, want %q", i, r.Kind, plugin.TypeVideoJS)
		}
		if r.Problem != "" {
			t.Fatalf("row %d problem = %q", i, r.Problem)
		}
		if r.Bytes != w.bytes {
			t.Fatalf("row %d declared bytes = %d, want %d", i, r.Bytes, w.bytes)
		}
	}
}

func TestInstallFixtureEntryIsAVideoSourceOnly(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, lib := openLibrary(t)
	server := fixtureServer(t)

	_, rows, err := Read(ctx, c, server.URL+"/vcvideo.json", lib.Sources())
	if err != nil {
		t.Fatalf("read fixture index: %v", err)
	}
	rec, err := Install(ctx, c, lib, rows[0])
	if err != nil {
		t.Fatalf("install fixture_video: %v", err)
	}
	if rec.Key != "fixture_video" || rec.Type != plugin.TypeVideoJS || rec.Version != "1.0.0" {
		t.Fatalf("record = %+v", rec)
	}
	if got := lib.ComicSources(); len(got) != 0 {
		t.Fatalf("the comic list holds the video source: %+v", got)
	}
	if !lib.IsInstalled("fixture_video") {
		t.Fatal("the installed video source is not in the library")
	}

	// The same index now says it is installed, with the version that is on disk.
	_, again, err := Read(ctx, c, server.URL+"/vcvideo.json", lib.Sources())
	if err != nil {
		t.Fatalf("re-read fixture index: %v", err)
	}
	if again[0].Status != subscription.StatusInstalled || again[0].InstalledVersion != "1.0.0" {
		t.Fatalf("row after install = %+v", again[0])
	}
	if again[1].Status != subscription.StatusNew || again[2].Status != subscription.StatusNew {
		t.Fatalf("refused entries changed status: %+v", again[1:])
	}

	// A newer index version is offered as an update, not as installed.
	bumped := strings.Replace(string(mustRead(t, "testdata/vcvideo.json")), `"version": "1.0.0"`, `"version": "1.1.0"`, 1)
	_, bumpedRows, err := Parse([]byte(bumped), server.URL+"/vcvideo.json", lib.Sources())
	if err != nil {
		t.Fatalf("parse bumped index: %v", err)
	}
	if bumpedRows[0].Status != subscription.StatusUpdate || bumpedRows[0].InstalledVersion != "1.0.0" {
		t.Fatalf("bumped row = %+v", bumpedRows[0])
	}
}

func TestInstallRefusesAMismatchedSHA256(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, lib := openLibrary(t)
	server := fixtureServer(t)

	_, rows, err := Read(ctx, c, server.URL+"/vcvideo.json", lib.Sources())
	if err != nil {
		t.Fatalf("read fixture index: %v", err)
	}
	bad := rows[1]
	if bad.Plugin.Key != "fixture_bad_sha" {
		t.Fatalf("second fixture entry = %q", bad.Plugin.Key)
	}
	_, err = Install(ctx, c, lib, bad)
	if !errors.Is(err, plugin.ErrChecksum) {
		t.Fatalf("sha256 mismatch error = %v, want plugin.ErrChecksum", err)
	}
	t.Logf("refused: %v", err)
	var checksum *ChecksumError
	if !errors.As(err, &checksum) {
		t.Fatalf("error type = %T, want *ChecksumError", err)
	}
	// The message has to name both digests, not only "checksum failed": this is
	// what the window shows and what a bug report carries.
	if !strings.Contains(err.Error(), bad.Plugin.SHA256) {
		t.Fatalf("error does not name the declared sha256: %v", err)
	}
	if !strings.Contains(err.Error(), checksum.Got) || checksum.Got == bad.Plugin.SHA256 {
		t.Fatalf("error does not name the downloaded sha256: %v", err)
	}
	if !strings.Contains(err.Error(), "已拒绝安装") {
		t.Fatalf("error does not say the install was refused: %v", err)
	}
	if lib.IsInstalled("fixture_bad_sha") {
		t.Fatal("a source with a mismatched sha256 reached the registry")
	}
	if got := c.Plugins(); len(got) != 0 {
		t.Fatalf("registry holds %+v after a refused install", got)
	}
}

func TestInstallRefusesAMismatchedByteCount(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, lib := openLibrary(t)
	server := fixtureServer(t)

	_, rows, err := Read(ctx, c, server.URL+"/vcvideo.json", lib.Sources())
	if err != nil {
		t.Fatalf("read fixture index: %v", err)
	}
	bad := rows[2]
	if bad.Plugin.Key != "fixture_bad_bytes" {
		t.Fatalf("third fixture entry = %q", bad.Plugin.Key)
	}
	_, err = Install(ctx, c, lib, bad)
	if !errors.Is(err, ErrSize) {
		t.Fatalf("byte count error = %v, want ErrSize", err)
	}
	t.Logf("refused: %v", err)
	var size *SizeError
	if !errors.As(err, &size) {
		t.Fatalf("error type = %T, want *SizeError", err)
	}
	if size.Want != bad.Bytes || size.Got == size.Want {
		t.Fatalf("size error = %+v, declared %d", size, bad.Bytes)
	}
	if lib.IsInstalled("fixture_bad_bytes") {
		t.Fatal("a source with a mismatched byte count reached the registry")
	}
}

func TestAnUnusableBytesFieldIsReportedAndRefused(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c, lib := openLibrary(t)
	doc := `{"$schema":"vcvideo/1","name":"bytes field","plugins":[
		{"type":"js","key":"odd_bytes","name":"Odd bytes","version":"1.0.0","url":"https://example.invalid/odd.js","bytes":"7798"}
	]}`
	_, rows, err := Parse([]byte(doc), "https://example.invalid/vcvideo.json", nil)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(rows) != 1 || rows[0].Problem == "" {
		t.Fatalf("rows = %+v, want one row with a problem", rows)
	}
	if _, err := Install(ctx, c, lib, rows[0]); err == nil {
		t.Fatal("a row with an unusable bytes field was installed")
	}
}

// A comic index handed to the video reader has to be refused with the parser's
// own reason, not half-read as a video index.
func TestComicIndexIsNotAVideoIndex(t *testing.T) {
	_, lib := openLibrary(t)
	doc := `[{"name":"Comic","key":"comic","version":"1.0.0","url":"https://example.invalid/c.js"}]`
	if _, _, err := Parse([]byte(doc), "https://example.invalid/vcvideo.json", lib.Sources()); err == nil {
		t.Fatal("a comic index parsed as a video index")
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return body
}
