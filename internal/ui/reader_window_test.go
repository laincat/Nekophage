package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The reader window's body is built before its web view exists, so it has to run
// again once the web view is there. A body made with plain ui.View runs once: the
// window then keeps the body that had nothing to place, and the reader shows its
// toolbar over an empty page while the page itself renders.
//
// This pins the mechanism; the placement itself is checked against a real window
// by scripts/desktop-probes.sh, which is where a window tree exists.
func TestReaderBodyRunsAgainAfterTheWebViewAppears(t *testing.T) {
	runs := 0
	tt := ui.NewTester(rerender(func() { runs++ }), 400, 300)
	tt.Frame()
	if runs != 1 {
		t.Fatalf("the body ran %d times on the first frame", runs)
	}
	bump()
	tt.Frame()
	if runs != 2 {
		t.Fatal("the body did not run again after the redraw: a reader window would keep the body built before its web view")
	}
}
