package presentation

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// The reader and player are web pages, and a window that is dark green beside a
// page that is blue-grey looks like two programs. The two palettes live in one
// place (this package) and the pages restate them in CSS, because they cannot
// import Go: this test is what keeps the copies honest.
func TestPagesUseTheWindowPalettes(t *testing.T) {
	pages := []struct {
		name      string
		path      string
		darkBlock string
		lightBlk  string
	}{
		{"reader", "../reader/assets/reader.html", `:root[data-theme="dark"]`, `:root[data-theme="light"]`},
		{"player", "../player/assets/player.html", ":root {", "@media (prefers-color-scheme: light)"},
	}
	for _, page := range pages {
		html := readAsset(t, page.path)
		checkVars(t, page.name+" dark", cssBlock(t, html, page.darkBlock), map[string]style.Color{
			"--bg":     Dark().Background,
			"--fg":     Dark().Text,
			"--muted":  Dark().TextMuted,
			"--line":   Dark().Border,
			"--accent": Dark().Accent,
		})
		checkVars(t, page.name+" light", cssBlock(t, html, page.lightBlk), map[string]style.Color{
			"--bg":     Light().Background,
			"--fg":     Light().Text,
			"--muted":  Light().TextMuted,
			"--line":   Light().Border,
			"--accent": Light().Accent,
		})
	}
}

func readAsset(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return string(data)
}

// cssBlock is the text between the selector and its closing brace, wherever the
// selector appears first.
func cssBlock(t *testing.T, html, selector string) string {
	t.Helper()
	i := strings.Index(html, selector)
	if i < 0 {
		t.Fatalf("%q not found", selector)
	}
	rest := html[i+len(selector):]
	j := strings.Index(rest, "}")
	if j < 0 {
		t.Fatalf("%q has no closing brace", selector)
	}
	return rest[:j]
}

var cssVar = regexp.MustCompile(`--([a-z-]+)\s*:\s*(#[0-9a-fA-F]{6})`)

func checkVars(t *testing.T, where, block string, want map[string]style.Color) {
	t.Helper()
	found := map[string]style.Color{}
	for _, m := range cssVar.FindAllStringSubmatch(block, -1) {
		name := "--" + m[1]
		if _, ok := want[name]; !ok {
			continue
		}
		found[name] = hexColor(m[2])
	}
	for name, color := range want {
		got, ok := found[name]
		if !ok {
			t.Fatalf("%s: %s is not set", where, name)
		}
		if got.R != color.R || got.G != color.G || got.B != color.B {
			t.Fatalf("%s: %s = %s, but the window palette says %s", where, name, hexOf(got), hexOf(color))
		}
	}
}

func hexColor(s string) style.Color {
	return style.RGB(hexByte(s[1:]), hexByte(s[3:]), hexByte(s[5:]))
}

func hexByte(s string) uint8 {
	var n uint8
	for i := 0; i < 2; i++ {
		c := s[i]
		n <<= 4
		switch {
		case c >= '0' && c <= '9':
			n |= c - '0'
		case c >= 'a' && c <= 'f':
			n |= c - 'a' + 10
		case c >= 'A' && c <= 'F':
			n |= c - 'A' + 10
		}
	}
	return n
}

func hexOf(c style.Color) string {
	const digits = "0123456789abcdef"
	var b strings.Builder
	b.WriteByte('#')
	for _, v := range []uint8{c.R, c.G, c.B} {
		b.WriteByte(digits[v>>4])
		b.WriteByte(digits[v&0xf])
	}
	return b.String()
}
