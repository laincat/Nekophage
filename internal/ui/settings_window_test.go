package ui

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/laincat/nekophage/internal/core"
)

// The settings window has to carry the four things it is for: the appearance,
// where the data is, the way into the sources, and the backup flows. A section
// that quietly stops being drawn is the kind of thing a screenshot review can
// miss, so it is asked for by name.
func TestSettingsPageHasItsSections(t *testing.T) {
	c, err := core.Open(core.Options{DataDir: filepath.Join(t.TempDir(), "d"), AppVersion: "1.16.0", Locale: "zh_CN"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })

	a := &App{core: c, movePick: map[string]string{}}
	tt := ui.NewTester(a.settingsPage_, 720, 640)
	tt.Frame()
	for _, want := range []string{"外观", "数据目录", "漫画源", "备份", "打开源管理", "打开数据目录"} {
		if _, ok := tt.Find(want); !ok {
			t.Fatalf("%q is not on the settings page", want)
		}
	}
}
