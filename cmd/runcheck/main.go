// runcheck proves the desktop client's key paths on the machine it actually
// runs on, without a window. It exists so CI can say something stronger than
// "the unit tests passed on macOS": the real binary's packages, the real Core
// runtime, real loopback HTTP, real files.
//
//	go run ./cmd/runcheck -data-dir build/runcheck
//
// What it covers:
//   - Core's image pipeline: a source's image hook, HTTP fetch, a pixel
//     transform (modifyImage), and decoding the returned bytes.
//   - The resume path's local half: chapter list, reader page and first page,
//     through the same reader.Server the WebView talks to. WebView startup is
//     deliberately not part of this number; readercheck -timing measures that.
//   - The profile's storage: settings.json and shelf.json written, reopened and
//     read back from the paths the app uses.
//
// It does not open a window and does not prove anything about drawing,
// WebView startup, or a physical Mac's desktop session.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"image"
	_ "image/png"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/laincat/nekophage/internal/core"
	"github.com/laincat/nekophage/internal/probesite"
	"github.com/laincat/nekophage/internal/reader"
	"github.com/laincat/nekophage/internal/shelf"
	"github.com/laincat/nekophage/internal/sourceapi"
	"github.com/laincat/nekophage/internal/store"
	"github.com/laincat/nekophage/internal/vcmodule"
)

func main() {
	dataDir := flag.String("data-dir", "", "profile directory; a fresh one under the temp directory when empty")
	port := flag.Int("serve", 18731, "loopback port the fixture pages are served on")
	sourcePath := flag.String("source", "internal/reader/testdata/loopback_source.js", "comic source script with loopback pages")
	transformPath := flag.String("transform-source", "internal/reader/testdata/loopback_transform_source.js", "comic source whose modifyImage rotates pages")
	flag.Parse()

	if *dataDir == "" {
		dir, err := os.MkdirTemp("", "nk-runcheck-")
		if err != nil {
			log.Fatal(err)
		}
		*dataDir = dir
	}
	abs, err := filepath.Abs(*dataDir)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("runcheck: %s/%s, data-dir %s\n", runtime.GOOS, runtime.GOARCH, abs)

	stop, err := probesite.ServeOnePage(*port)
	if err != nil {
		log.Fatalf("loopback fixture: %v", err)
	}
	defer stop()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	openStart := time.Now()
	c, err := core.Open(core.Options{DataDir: abs, AppVersion: sourceapi.Level, Locale: "zh_CN"})
	if err != nil {
		log.Fatalf("open Core: %v", err)
	}
	defer c.Close()
	fmt.Printf("core: opened in %.1fms, data dir %s\n", ms(time.Since(openStart)), c.DataDir())

	key, err := install(ctx, c, *sourcePath)
	if err != nil {
		log.Fatalf("install %s: %v", *sourcePath, err)
	}
	transformKey, err := install(ctx, c, *transformPath)
	if err != nil {
		log.Fatalf("install %s: %v", *transformPath, err)
	}

	// --- Resume path, cold ---------------------------------------------------
	//
	// The app resumes from a stored history entry: no search and no details,
	// just the chapter's pages, the reader page and its first picture. This is
	// the first source call in this process, so the numbers include the JS
	// runtime starting up. WebView startup is not in them; readercheck -timing
	// measures that separately.
	srv := reader.New(c)
	start := time.Now()
	images, err := c.ChapterImages(ctx, key, "one", "1")
	if err != nil {
		log.Fatalf("cold chapter list: %v", err)
	}
	coldChapter := time.Since(start)
	if len(images) == 0 {
		log.Fatal("cold chapter list: no pages")
	}
	page, coldPage, err := serveReader(srv, key, "one", "1", "Loopback Comic")
	if err != nil {
		log.Fatalf("cold reader page: %v", err)
	}
	imgBytes, coldImage, err := serveFirstImage(srv, key, "one", "1", images[0])
	if err != nil {
		log.Fatalf("cold reader first image: %v", err)
	}
	if _, _, err := decode(imgBytes); err != nil {
		log.Fatalf("the reader's first image did not decode: %v", err)
	}
	fmt.Printf("resume-cold: chapter=%.1fms page=%.1fms first-image=%.1fms total=%.1fms (%d pages, reader page %d bytes; WebView startup not included)\n",
		ms(coldChapter), ms(coldPage), ms(coldImage), ms(coldChapter+coldPage+coldImage), len(images), len(page))

	// --- Core image pipeline -------------------------------------------------

	plain, ctype, fetchTime, err := fetch(ctx, c, key, "one", "1", images[0])
	if err != nil {
		log.Fatalf("fetch a page: %v", err)
	}
	plainW, plainH, err := decode(plain)
	if err != nil {
		log.Fatalf("decode the fetched page: %v", err)
	}
	if ctype != "image/png" {
		log.Fatalf("fetched content type = %q, want image/png", ctype)
	}
	if plainW != 320 || plainH != 1200 {
		log.Fatalf("fetched page = %dx%d, want the fixture's 320x1200", plainW, plainH)
	}
	fmt.Printf("image: fetch+decode %.1fms, %s %dx%d from %s\n", ms(fetchTime), ctype, plainW, plainH, images[0])

	// The second source asks Core to rotate the bitmap. A 1200x320 answer cannot
	// come from the server: the fixture always serves 320x1200, so this proves
	// the pixel path ran rather than the bytes being passed through.
	rotated, rotatedType, rotatedTime, err := fetch(ctx, c, transformKey, "one", "1", images[0])
	if err != nil {
		log.Fatalf("fetch through modifyImage: %v", err)
	}
	rotW, rotH, err := decode(rotated)
	if err != nil {
		log.Fatalf("decode the transformed page: %v", err)
	}
	if rotatedType != "image/png" {
		log.Fatalf("transformed content type = %q, want image/png", rotatedType)
	}
	if rotW != 1200 || rotH != 320 {
		log.Fatalf("transformed page = %dx%d, want 1200x320 (rotation did not run)", rotW, rotH)
	}
	fmt.Printf("image: modifyImage %.1fms, %s %dx%d (fixture serves 320x1200)\n", ms(rotatedTime), rotatedType, rotW, rotH)

	// --- Resume path, warm ---------------------------------------------------

	// A second pass in the same process: the difference is the source runtime
	// and first fetch warming up.
	warmStart := time.Now()
	if _, err := c.ChapterImages(ctx, key, "one", "1"); err != nil {
		log.Fatalf("warm chapter list: %v", err)
	}
	warmChapter := time.Since(warmStart)
	_, warmPage, err := serveReader(srv, key, "one", "1", "Loopback Comic")
	if err != nil {
		log.Fatalf("warm reader page: %v", err)
	}
	_, warmImage, err := serveFirstImage(srv, key, "one", "1", images[0])
	if err != nil {
		log.Fatalf("warm reader first image: %v", err)
	}
	fmt.Printf("resume-warm: chapter=%.1fms page=%.1fms first-image=%.1fms\n",
		ms(warmChapter), ms(warmPage), ms(warmImage))

	// The fixture's search and details still have to answer; keeping this after
	// the timings stops it from warming the cold ones.
	if _, _, err := catalog(ctx, c, key); err != nil {
		log.Fatalf("catalog: %v", err)
	}

	// --- Profile storage -----------------------------------------------------

	settingsPath, shelfPath, err := storage(abs, key)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("storage: settings %s, shelf %s\n", settingsPath, shelfPath)
	for _, path := range []string{settingsPath, shelfPath} {
		info, err := os.Stat(path)
		if err != nil {
			log.Fatalf("storage: %v", err)
		}
		if info.Size() == 0 {
			log.Fatalf("storage: %s is empty", path)
		}
	}

	fmt.Println("runcheck: PASS")
}

// ms reports a duration in milliseconds with sub-millisecond detail, so a fast
// loopback path does not read as a suspicious zero.
func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// install reads a source script and installs it the way the app does.
func install(ctx context.Context, c *core.Core, path string) (string, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	rec, err := c.Install(ctx, string(body), path, "")
	if err != nil {
		return "", err
	}
	return rec.Key, nil
}

// catalog asks the fixture's search and details for its one comic, so the
// scripted source is proven to answer more than direct chapter calls.
func catalog(ctx context.Context, c *core.Core, key string) (string, string, error) {
	options, err := c.DefaultOptions(ctx, key)
	if err != nil {
		return "", "", err
	}
	page, err := c.Search(ctx, key, "probe", options, 1)
	if err != nil {
		return "", "", err
	}
	if len(page.Comics) == 0 {
		return "", "", fmt.Errorf("search matched nothing")
	}
	d, err := c.Details(ctx, key, page.Comics[0].ID)
	if err != nil {
		return "", "", err
	}
	if len(d.Chapters) == 0 {
		return "", "", fmt.Errorf("details listed no chapters")
	}
	return page.Comics[0].ID, d.Title, nil
}

// fetch times one image through Core and returns its bytes and type.
func fetch(ctx context.Context, c *core.Core, key, comicID, chapterID, url string) ([]byte, string, time.Duration, error) {
	start := time.Now()
	data, ctype, err := c.FetchImage(ctx, key, url, comicID, chapterID)
	return data, ctype, time.Since(start), err
}

// decode reads an image's real dimensions from the bytes, which also proves the
// bytes are a picture and not an HTML error page.
func decode(data []byte) (int, int, error) {
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return 0, 0, err
	}
	if format != "png" {
		return 0, 0, fmt.Errorf("decoded %s, want png", format)
	}
	return img.Bounds().Dx(), img.Bounds().Dy(), nil
}

// serveReader asks the reader server for its page and times the answer.
func serveReader(s *reader.Server, key, comicID, chapter, title string) ([]byte, time.Duration, error) {
	u := reader.ReaderURL(key, comicID, chapter, title)
	rec := httptest.NewRecorder()
	start := time.Now()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, u, nil))
	elapsed := time.Since(start)
	if rec.Code != http.StatusOK {
		return nil, elapsed, fmt.Errorf("reader page answered %d", rec.Code)
	}
	if rec.Body.Len() == 0 {
		return nil, elapsed, fmt.Errorf("reader page is empty")
	}
	return rec.Body.Bytes(), elapsed, nil
}

// serveFirstImage asks the reader for one page through the same handler the
// WebView uses and times the answer.
func serveFirstImage(s *reader.Server, key, comicID, chapter, imageURL string) ([]byte, time.Duration, error) {
	u := reader.ImageURL(key, comicID, chapter, imageURL)
	rec := httptest.NewRecorder()
	start := time.Now()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, u, nil))
	elapsed := time.Since(start)
	if rec.Code != http.StatusOK {
		return nil, elapsed, fmt.Errorf("reader image answered %d", rec.Code)
	}
	return rec.Body.Bytes(), elapsed, nil
}

// storage writes and reopens the profile's two record files. The values are
// chosen so a default file cannot pass: the reader gap, direction and shelf page
// only come back if this run's write landed on disk.
func storage(dataDir, sourceKey string) (string, string, error) {
	st, err := store.OpenSettings(dataDir)
	if err != nil {
		return "", "", err
	}
	base := vcmodule.DefaultSettings()
	base.Reader.PageGap = 37
	base.Reader.Direction = "rtl"
	base.Reader.AutoNext = true
	if err := st.WriteBase(base); err != nil {
		return "", "", err
	}
	reopened, err := store.OpenSettings(dataDir)
	if err != nil {
		return "", "", err
	}
	got, err := reopened.ReadBase()
	if err != nil {
		return "", "", err
	}
	if got.Reader.PageGap != 37 || got.Reader.Direction != "rtl" || !got.Reader.AutoNext {
		return "", "", fmt.Errorf("settings did not survive reopen: %+v", got.Reader)
	}

	sh, err := shelf.Open(dataDir)
	if err != nil {
		return "", "", err
	}
	if err := sh.Record(shelf.History{
		Comic:        shelf.Comic{Source: sourceKey, ID: "one", Title: "Loopback Comic"},
		Chapter:      "Chapter 1",
		ChapterIndex: 1,
		Page:         2,
		Percent:      40,
	}); err != nil {
		return "", "", err
	}
	again, err := shelf.Open(dataDir)
	if err != nil {
		return "", "", err
	}
	h, ok := again.HistoryEntry(sourceKey, "one")
	if !ok || h.Page != 2 || h.Percent != 40 || h.Chapter != "Chapter 1" {
		return "", "", fmt.Errorf("shelf did not survive reopen: %+v, ok=%v", h, ok)
	}

	settingsPath := reopened.Path()
	shelfPath := filepath.Join(again.Root(), "shelf.json")
	return settingsPath, shelfPath, nil
}
