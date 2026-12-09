// Package videoindex reads video subscription indexes ("vcvideo.json") and
// installs their entries through Core.
//
// A vcvideo.json is a JSON object whose "$schema" is "vcvideo/1", not the bare
// array a comic index is. Core already parses and validates the document
// (subscription.Parse) and its registry enforces the entry's key and sha256,
// but Core's gohost library only wraps the comic index install. This package is
// the client side of the video one: read the index, compare it with what is
// installed, then download, check the declared sha256 and byte count, and hand
// the body to the persisted install path.
//
// The byte count is checked here because the index format carries "bytes" and
// the Core type does not: a truncated download can have the right key and a
// readable script while being half a file, and the index is what says how big
// it should be.
package videoindex

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/laincat/nekophage/internal/core"
	"github.com/laincat/veneracat-core/comic/js"
	"github.com/laincat/veneracat-core/comic/version"
	"github.com/laincat/veneracat-core/gohost/library"
	"github.com/laincat/veneracat-core/plugin"
	"github.com/laincat/veneracat-core/subscription"
)

// MaxDownloadBytes bounds an index or a source file, the same way Core's own
// installer does.
const MaxDownloadBytes = 4 << 20

// ErrSize means the download's length is not the byte count the index declares.
var ErrSize = errors.New("videoindex: downloaded byte count does not match the index")

// Row is one entry of a video index with what this app can do with it.
type Row struct {
	Plugin subscription.Plugin
	// Kind is the registry type the entry maps to (video-js, Kazumi rule, …).
	Kind plugin.Type
	// Status is the entry against the installed sources, using the same values
	// the comic index uses: new, update, installed, too-new.
	Status           subscription.Status
	InstalledVersion string
	// Bytes is the size the index declares, 0 when it declares none.
	Bytes int64
	// Problem is why this row cannot be installed as it stands, empty when it
	// can. A bad "bytes" field and a key already taken by another kind both
	// land here: the index says something this client cannot honour.
	Problem string
}

// ChecksumError is a download whose sha256 is not the one the index declares.
type ChecksumError struct {
	Key  string
	Want string
	Got  string
}

func (e *ChecksumError) Error() string {
	return fmt.Sprintf("视频源 %s：下载内容的 sha256 与订阅声明不一致（订阅 %s，实际 %s），已拒绝安装", e.Key, e.Want, e.Got)
}

// Unwrap lets a caller test errors.Is(err, plugin.ErrChecksum).
func (e *ChecksumError) Unwrap() error { return plugin.ErrChecksum }

// SizeError is a download whose length is not the one the index declares.
type SizeError struct {
	Key  string
	Want int64
	Got  int64
}

func (e *SizeError) Error() string {
	return fmt.Sprintf("视频源 %s：下载了 %d 字节，订阅声明 %d 字节，大小不一致，已拒绝安装", e.Key, e.Got, e.Want)
}

// Unwrap lets a caller test errors.Is(err, ErrSize).
func (e *SizeError) Unwrap() error { return ErrSize }

// Read downloads and parses a vcvideo index and compares it with installed.
func Read(ctx context.Context, c *core.Core, rawURL string, installed []plugin.Record) (*subscription.Index, []Row, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, nil, errors.New("videoindex: 视频订阅地址为空")
	}
	body, _, err := c.Transport().Fetch(ctx, rawURL, MaxDownloadBytes)
	if err != nil {
		return nil, nil, err
	}
	return Parse(body, rawURL, installed)
}

// Parse decodes and validates an index the app already holds.
func Parse(body []byte, rawURL string, installed []plugin.Record) (*subscription.Index, []Row, error) {
	idx, err := subscription.Parse(body, rawURL)
	if err != nil {
		return nil, nil, err
	}
	declared := declaredSizes(body)
	installedByKey := make(map[string]plugin.Record, len(installed))
	for _, rec := range installed {
		installedByKey[rec.Key] = rec
	}
	// minCoreVersion gates a video plugin against Core's own API level, not
	// against the comic source level the app reports: the same comparison
	// Core's loader makes when the script declares the field.
	coreLevel := strings.SplitN(js.CoreVersion, "-", 2)[0]
	rows := make([]Row, 0, len(idx.Plugins))
	for _, p := range idx.Plugins {
		row := Row{Plugin: p, Bytes: declared[p.Key].bytes}
		row.Kind, err = plugin.FromVideoIndex(p.Type)
		if err != nil {
			// Parse already rejects unknown types; keep the row visible anyway
			// rather than dropping what the index listed.
			row.Problem = err.Error()
			rows = append(rows, row)
			continue
		}
		if problem := declared[p.Key].problem; problem != "" {
			row.Problem = problem
		}
		// The persisted install path (library.InstallExpecting) keeps the script
		// URL as the record's origin but not the index address, so "installed
		// from another index" cannot be told from "installed" here. A source
		// whose key is on disk is reported as installed, never as new: offering
		// another install would only hit the registry's key collision.
		current, found := installedByKey[p.Key]
		switch {
		case found && current.Type != row.Kind:
			// Core refuses a same-key install of another kind, and replacing a
			// comic source with a video provider is not what the index means.
			row.Problem = fmt.Sprintf("key %s 已安装为%s，不能当作%s安装", p.Key, kindLabel(current.Type), kindLabel(row.Kind))
		case p.MinCoreVersion != "" && version.Newer(p.MinCoreVersion, coreLevel):
			row.Status = subscription.StatusTooNew
		case !found:
			row.Status = subscription.StatusNew
		case version.Newer(p.Version, current.Version):
			row.Status = subscription.StatusUpdate
		default:
			row.Status = subscription.StatusInstalled
		}
		if found {
			row.InstalledVersion = current.Version
		}
		rows = append(rows, row)
	}
	return idx, rows, nil
}

// Install downloads one entry and installs it. The downloaded body has to match
// the sha256 the index declares (when it declares one) and the declared byte
// count (when it declares one) before anything reaches the registry.
func Install(ctx context.Context, c *core.Core, lib *library.Library, row Row) (*plugin.Record, error) {
	if row.Problem != "" {
		return nil, errors.New(row.Problem)
	}
	kind, err := plugin.FromVideoIndex(row.Plugin.Type)
	if err != nil {
		return nil, err
	}
	body, _, err := c.Transport().Fetch(ctx, row.Plugin.URL, MaxDownloadBytes)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	got := hex.EncodeToString(sum[:])
	if row.Plugin.SHA256 != "" && got != row.Plugin.SHA256 {
		return nil, &ChecksumError{Key: row.Plugin.Key, Want: row.Plugin.SHA256, Got: got}
	}
	if row.Bytes > 0 && int64(len(body)) != row.Bytes {
		return nil, &SizeError{Key: row.Plugin.Key, Want: row.Bytes, Got: int64(len(body))}
	}
	// InstallExpecting is the persisted path: it installs or replaces the key,
	// keeps the enabled state on an update, writes the records back, and the
	// registry checks the key and sha256 again under its operation lock. Core's
	// gohost layer has no video-index wrapper, so this is the same registry call
	// InstallFromVideoIndex makes, made through the layer that persists.
	return lib.InstallExpecting(ctx, row.Plugin.Key, kind, string(body), row.Plugin.URL, row.Plugin.SHA256)
}

// byteDecl is what the index says about one entry's file size.
type byteDecl struct {
	bytes   int64
	problem string
}

// declaredSizes reads the optional "bytes" field, which Core's index type does
// not carry. An entry without it is not a problem; an entry whose value is not
// a byte count is, because the index then says something the check cannot use.
func declaredSizes(body []byte) map[string]byteDecl {
	var doc struct {
		Plugins []struct {
			Key   string          `json:"key"`
			Bytes json.RawMessage `json:"bytes"`
		} `json:"plugins"`
	}
	out := map[string]byteDecl{}
	if err := json.Unmarshal(body, &doc); err != nil {
		return out
	}
	for _, p := range doc.Plugins {
		decl := byteDecl{}
		if len(p.Bytes) > 0 && string(p.Bytes) != "null" {
			var n int64
			if err := json.Unmarshal(p.Bytes, &n); err != nil || n < 0 {
				decl.problem = fmt.Sprintf("订阅里的 bytes 不是有效的字节数：%s", string(p.Bytes))
			} else {
				decl.bytes = n
			}
		}
		out[p.Key] = decl
	}
	return out
}

func kindLabel(t plugin.Type) string {
	switch t {
	case plugin.TypeVideoJS:
		return "视频源"
	case plugin.TypeKazumi:
		return "Kazumi 规则"
	case plugin.TypeAniBaka:
		return "AniBaka 规则"
	case plugin.TypeNovelJS:
		return "小说源"
	case plugin.TypeBuiltin:
		return "内置视频源"
	default:
		return "漫画源"
	}
}
