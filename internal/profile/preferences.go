package profile

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func PreferencesPath(dir string) string { return filepath.Join(dir, "ui.json") }

// Preferences is what the window remembers between launches.
type Preferences struct {
	Source string `json:"source,omitempty"`
	Query  string `json:"query,omitempty"`
	// Folder is the favourite folder kept last, so the next comic goes there
	// without choosing it again.
	Folder string `json:"folder,omitempty"`
	// Theme is the window appearance: dark, light, or the desktop's own.
	Theme string `json:"theme,omitempty"`
}

// ReadPreferences loads what the window remembered. A missing or unreadable
// file is not an error: the window starts empty.
func ReadPreferences(path string) (Preferences, bool) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return Preferences{}, false
	}
	var s Preferences
	if json.Unmarshal(data, &s) != nil {
		return Preferences{}, false
	}
	return s, true
}

// WritePreferences saves what the window remembers. A caller that changes one
// field reads what is there first, so the others survive.
func WritePreferences(path string, s Preferences) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Written beside the file and renamed over it, so a crash leaves the
	// earlier preferences rather than half of them.
	f, err := os.CreateTemp(dir, ".ui-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
