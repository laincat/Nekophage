package ui

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"

	"github.com/laincat/nekophage/internal/core"
	"github.com/laincat/nekophage/internal/profile"
	"github.com/laincat/nekophage/internal/store"
)

// A window that has never chosen an appearance is dark, and a value that names
// nothing is not trusted into the theme: an edited profile must not leave the
// app drawing with no palette at all.
func TestAppearanceSourceDefaultsToDark(t *testing.T) {
	for _, saved := range []string{"", "sepia", "DARK", " dark"} {
		if got := appearanceSource(saved); got != mygo.ThemeDark {
			t.Fatalf("appearanceSource(%q) = %q, want %q", saved, got, mygo.ThemeDark)
		}
	}
	for _, want := range []mygo.ThemeSource{mygo.ThemeDark, mygo.ThemeLight, mygo.ThemeSystem} {
		if got := appearanceSource(string(want)); got != want {
			t.Fatalf("appearanceSource(%q) = %q", want, got)
		}
	}
}

// One press goes dark, light, the desktop's own, and back, so the control
// reaches every choice.
func TestAppearanceCyclesEveryChoice(t *testing.T) {
	seen := map[mygo.ThemeSource]bool{}
	current := mygo.ThemeDark
	for range appearanceSources {
		if seen[current] {
			t.Fatalf("%q came round twice", current)
		}
		seen[current] = true
		if appearanceLabel(current) == "" {
			t.Fatalf("%q has no label", current)
		}
		current = nextAppearance(current)
	}
	if current != mygo.ThemeDark {
		t.Fatalf("after a full cycle the choice is %q", current)
	}
	if got := nextAppearance("sepia"); got != appearanceSources[0] {
		t.Fatalf("nextAppearance of an unknown choice = %q", got)
	}
}

// Saving the appearance keeps the source, query and folder the window
// remembered: the two are written to one file.
func TestSaveAppearanceKeepsTheOtherPreferences(t *testing.T) {
	path := profile.PreferencesPath(filepath.Join(t.TempDir(), "d"))
	if err := profile.WritePreferences(path, profile.Preferences{Source: "manga_dex", Query: "one piece", Folder: "追更"}); err != nil {
		t.Fatal(err)
	}
	a := &App{}
	if err := a.saveAppearanceTo(path, mygo.ThemeLight); err != nil {
		t.Fatal(err)
	}
	got, ok := profile.ReadPreferences(path)
	if !ok {
		t.Fatal("preferences unreadable after saving the appearance")
	}
	if got.Theme != string(mygo.ThemeLight) {
		t.Fatalf("theme = %q", got.Theme)
	}
	if got.Source != "manga_dex" || got.Query != "one piece" || got.Folder != "追更" {
		t.Fatalf("other preferences lost: %+v", got)
	}
	// And the other direction: saving the search state must not drop the
	// appearance.
	if err := a.saveAppearanceTo(path, mygo.ThemeSystem); err != nil {
		t.Fatal(err)
	}
	a.saveSettingsTo(path, "other_src", "another")
	got, _ = profile.ReadPreferences(path)
	if got.Source != "other_src" || got.Query != "another" {
		t.Fatalf("search state not saved: %+v", got)
	}
	if got.Theme != string(mygo.ThemeSystem) {
		t.Fatalf("saving the search state dropped the appearance: %+v", got)
	}
}

// Choosing an appearance writes the choice and keeps it in the app, so the
// control's next press and the next launch both see it. A window is not needed:
// the write is the part that must not be lost.
func TestChangeAppearanceSavesTheChoice(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "d")
	c, err := core.Open(core.Options{DataDir: dataDir, AppVersion: "1.16.0", Locale: "zh_CN"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })

	a := &App{core: c}
	a.changeAppearance(mygo.ThemeLight)
	a.appearanceWrites.Wait()

	a.mu.Lock()
	got := a.appearance
	a.mu.Unlock()
	if got != mygo.ThemeLight {
		t.Fatalf("app appearance = %q", got)
	}
	prefs, ok := profile.ReadPreferences(profile.PreferencesPath(dataDir))
	if !ok || prefs.Theme != string(mygo.ThemeLight) {
		t.Fatalf("saved appearance = %+v (ok %v)", prefs, ok)
	}
}

// The reader is a web page and asks the settings store for its theme, so the
// choice has to reach the store, not only the window.
func TestReaderThemeFollowsTheChosenAppearance(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "d")
	c, err := core.Open(core.Options{DataDir: dataDir, AppVersion: "1.16.0", Locale: "zh_CN"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })

	a := &App{core: c}
	if err := a.writeReaderTheme(mygo.ThemeLight); err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenSettings(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	base, err := st.ReadBase()
	if err != nil {
		t.Fatal(err)
	}
	if base.Reader.Theme != "light" {
		t.Fatalf("reader theme = %q, want light", base.Reader.Theme)
	}
	// Choosing it again writes nothing, and choosing another changes it.
	if err := a.writeReaderTheme(mygo.ThemeLight); err != nil {
		t.Fatal(err)
	}
	if err := a.writeReaderTheme(mygo.ThemeDark); err != nil {
		t.Fatal(err)
	}
	base, err = st.ReadBase()
	if err != nil {
		t.Fatal(err)
	}
	if base.Reader.Theme != "dark" {
		t.Fatalf("reader theme = %q, want dark", base.Reader.Theme)
	}
}
