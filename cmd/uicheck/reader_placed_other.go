//go:build !windows

package main

// webViewInWindow has no cross-platform answer: which window the web view is
// placed in is the platform's business. The check skips there rather than
// guessing, and says so.
func webViewInWindow() (bool, string) {
	return false, "the window tree is only inspected on Windows"
}
