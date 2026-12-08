package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/laincat/nekophage/internal/shelf"
)

// A shelf file that cannot be read is reported at startup, while the window is
// being made. The report used to take the app's lock and then call setNotice,
// which takes it again: a start that could not read the shelf hung the window
// with no error and no way out. The write is the part that must finish.
func TestUnreadableShelfIsReportedWithoutHanging(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "shelf.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := shelf.Open(dir)
	if err == nil {
		t.Fatal("a corrupt shelf file opened without an error")
	}

	a := &App{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.reportShelfError(err)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("reporting an unreadable shelf took the lock twice and hung the window")
	}

	a.mu.Lock()
	notice := a.notice
	a.mu.Unlock()
	if !strings.Contains(notice, "读取书架失败") {
		t.Fatalf("notice = %q", notice)
	}
}

// setNoticeLocked is the half a caller may use while it holds the lock. Pinning
// that it takes no lock is what stops the next caller from repeating the hang.
func TestSetNoticeLockedTakesNoLock(t *testing.T) {
	a := &App{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.mu.Lock()
		a.setNoticeLocked("持锁时写入")
		a.mu.Unlock()
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("setNoticeLocked took the lock a second time")
	}
	a.mu.Lock()
	got := a.notice
	a.mu.Unlock()
	if got != "持锁时写入" {
		t.Fatalf("notice = %q", got)
	}
}
