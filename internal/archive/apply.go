package archive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/laincat/nekophage/internal/searches"
	"github.com/laincat/nekophage/internal/shelf"
	"github.com/laincat/veneracat-core/backup"
	"github.com/laincat/veneracat-core/comic/hostapi"
	"github.com/laincat/veneracat-core/gohost/cookies"
	"github.com/laincat/veneracat-core/gohost/library"
	"github.com/laincat/veneracat-core/plugin"
)

type Applied struct {
	Sources, Fields, History, Favourites, Searches, Pages, Cookies int
	// Failed carries the sources the archive held but this client could not
	// install: which one, why, and whether trying again could help. A summary
	// that only says "some failed" cannot be acted on.
	Failed []FailedSource
}

// FailedSource is one source an import could not install.
type FailedSource struct {
	Key    string
	Reason string
	// Retryable is true when the failure looks temporary — a network problem or
	// a cancelled read — and false when the script itself was refused, which
	// trying again will not change.
	Retryable bool
}

// retryableFailure reports whether an install error is worth trying again.
func retryableFailure(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, temporary := range []string{"timeout", "deadline", "connection", "network", "temporary", "eof", "reset by peer", "context canceled"} {
		if strings.Contains(message, temporary) {
			return true
		}
	}
	return false
}

// Progress says how far an apply has got: what it is installing now, and how
// many of the archive's sources are done. It is called from the apply's own
// goroutine, so a caller shows it through its own window.
type Progress struct {
	Done, Total int
	Source      string
}

// Apply imports what a backup holds. It is ApplyWithProgress without the
// progress calls.
func Apply(ctx context.Context, b *Backup, lib *library.Library, sh *shelf.Shelf, history *searches.Store) (Applied, error) {
	return ApplyWithProgress(ctx, b, lib, sh, history, nil)
}

// ApplyWithProgress imports what a backup holds and reports each source as it
// goes, so a long import is visible rather than a still window.
func ApplyWithProgress(ctx context.Context, b *Backup, lib *library.Library, sh *shelf.Shelf, history *searches.Store, progress func(Progress)) (Applied, error) {
	var result Applied
	var failures error
	failedSources := make(map[string]bool)
	total := 0
	for _, source := range b.Plan.Sources {
		if source.Script != "" {
			total++
		}
	}
	done := 0
	for _, source := range b.Plan.Sources {
		if err := ctx.Err(); err != nil {
			return result, errors.Join(failures, err)
		}
		if source.Script == "" {
			continue
		}
		if progress != nil {
			progress(Progress{Done: done, Total: total, Source: source.Key})
		}
		_, err := lib.InstallExpecting(ctx, source.Key, plugin.TypeComic, source.Script, "backup:"+source.Key, "")
		done++
		if err != nil {
			failedSources[source.Key] = true
			result.Failed = append(result.Failed, FailedSource{Key: source.Key, Reason: err.Error(), Retryable: retryableFailure(err)})
			failures = errors.Join(failures, fmt.Errorf("%s: %w", source.Key, err))
			continue
		}
		result.Sources++
	}
	for _, position := range b.Positions() {
		if err := ctx.Err(); err != nil {
			return result, errors.Join(failures, err)
		}
		chapter := ""
		if position.Episode > 0 {
			chapter = "第 " + strconv.Itoa(position.Episode) + " 话"
		}
		merged, err := sh.Merge(shelf.History{
			Comic:   shelf.Comic{Source: position.Source, ID: position.ID, Title: position.Title, Author: position.Author, Cover: position.Cover},
			Chapter: chapter, ChapterIndex: position.Episode - 1, Page: position.Page, Time: position.Time,
		})
		failures = errors.Join(failures, err)
		if merged && err == nil {
			result.History++
		}
	}
	for _, folder := range b.Favourites() {
		for _, item := range folder.Items {
			if err := ctx.Err(); err != nil {
				return result, errors.Join(failures, err)
			}
			added, err := sh.Add(folder.Name, shelf.Comic{Source: item.Source, ID: item.ID, Title: item.Title, Author: item.Author, Cover: item.Cover})
			failures = errors.Join(failures, err)
			if added && err == nil {
				result.Favourites++
			}
		}
	}
	pages, err := b.Pages()
	failures = errors.Join(failures, err)
	for _, page := range pages {
		if err := ctx.Err(); err != nil {
			return result, errors.Join(failures, err)
		}
		err := sh.KeepPage(shelf.ImageFavourite{Source: page.Source, ComicID: page.ComicID, ComicTitle: page.ComicTitle,
			ChapterID: page.ChapterID, ChapterIndex: page.ChapterIndex, ChapterName: page.ChapterName, Page: page.Page, URL: page.URL, Time: page.Time})
		failures = errors.Join(failures, err)
		if err == nil {
			result.Pages++
		}
	}
	if err := ctx.Err(); err != nil {
		return result, errors.Join(failures, err)
	}
	installed := []string{}
	for _, source := range lib.ComicSources() {
		if !failedSources[source.Key] {
			installed = append(installed, source.Key)
		}
	}
	result.Cookies, err = restoreCookies(b.Plan, lib.Jar(), installed, time.Now())
	failures = errors.Join(failures, err)
	if history != nil && len(b.Content.SearchHistory) > 0 {
		result.Searches, err = history.Merge(b.Content.SearchHistory)
		failures = errors.Join(failures, err)
	}
	data, err := b.SourceData()
	failures = errors.Join(failures, err)
	for _, source := range data {
		if err := ctx.Err(); err != nil {
			return result, errors.Join(failures, err)
		}
		if failedSources[source.Key] {
			continue
		}
		values := make(map[string]json.RawMessage, len(source.Fields))
		for _, field := range source.Fields {
			values[field.Name] = field.Value
		}
		fields, settings, err := lib.ImportSourceValues(ctx, source.Key, values)
		result.Fields += fields + settings
		failures = errors.Join(failures, err)
	}
	return result, failures
}

func restoreCookies(plan *backup.Plan, jar *cookies.Jar, installed []string, now time.Time) (int, error) {
	if plan == nil || len(plan.Cookies) == 0 || len(plan.CookieTargets) == 0 {
		return 0, nil
	}
	present := make(map[string]bool, len(installed))
	for _, key := range installed {
		present[key] = true
	}
	rows := toNetCookies(plan.Cookies, now)
	if len(rows) == 0 {
		return 0, nil
	}
	var failures error
	written := 0
	for _, target := range plan.CookieTargets {
		if !present[target] {
			continue
		}
		if err := jar.Import(hostapi.Partition(target), rows); err != nil {
			failures = errors.Join(failures, fmt.Errorf("%s: %w", target, err))
			continue
		}
		written += len(rows)
	}
	return written, failures
}

// toNetCookies turns a backup's cookie rows into the shape the jar imports.
//
// Expiry is milliseconds since the epoch in the backup and a time here; a row
// without one is a session cookie and stays without one.
func toNetCookies(rows []backup.Cookie, now time.Time) []*http.Cookie {
	out := make([]*http.Cookie, 0, len(rows))
	for _, row := range rows {
		c := &http.Cookie{Name: row.Name, Value: row.Value, Domain: row.Domain, Path: row.Path,
			Secure: row.Secure, HttpOnly: row.HTTPOnly}
		if row.Expires != nil && *row.Expires > 0 {
			when := time.UnixMilli(*row.Expires)
			// Already expired: the jar would never send it, yet the summary
			// would count it as a restored sign-in. Skip it instead.
			if !when.After(now) {
				continue
			}
			c.Expires = when
		}
		out = append(out, c)
	}
	return out
}
