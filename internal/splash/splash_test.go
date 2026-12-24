package splash

import (
	"bytes"
	"image/png"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/Hale-Linux/boot/internal/words"
	"github.com/Hale-Linux/brand"
)

var once = sync.OnceValues(Files)

func theme(t *testing.T) map[string][]byte {
	t.Helper()
	f, err := once()
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func width(t *testing.T, f map[string][]byte, name string) int {
	t.Helper()
	c, err := png.DecodeConfig(bytes.NewReader(f[name]))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return c.Width
}

// Plymouth knows no other language than its own, and it says nothing when a picture is missing.
func TestScriptAndFilesFitTogether(t *testing.T) {
	f := theme(t)
	used := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?:Picture \(|Show \(\w+(?:\[\w+\])?, )"([a-z]+)"|dir \+ "/([a-z]+)\.png"`).FindAllStringSubmatch(script, -1) {
		used[m[1]+m[2]] = true
	}
	for _, name := range []string{"glow", "line", "field", "track", "broken", "ring", "caret", "dot", "heavy", "percent", "digit"} {
		if !used[name] {
			t.Errorf("the script does not use %s", name)
		}
	}
	for _, s := range Sizes {
		for name := range used {
			switch name {
			case "ring", "digit":
				name += "0"
			}
			if f[s.Dir+"/"+name+".png"] == nil {
				t.Errorf("%s/%s.png is missing", s.Dir, name)
			}
		}
	}
	for _, w := range words.Splash {
		if !strings.Contains(script, `"`+w.Key+`"`) {
			t.Errorf("the script never shows %q", w.Key)
		}
	}
	for _, m := range regexp.MustCompile(`(?:key|second|state|field_kind|return) = ?"([a-z-]+)"|return "([a-z-]+)"`).FindAllStringSubmatch(script, -1) {
		name := m[1] + m[2]
		if f["m/en-"+name+".png"] == nil {
			t.Errorf("the script shows the text %q, which nobody wrote", name)
		}
	}
}

// The parser of Plymouth 26 rejects these; plymouthd then shows nothing at all.
func TestScriptIsWrittenForPlymouth(t *testing.T) {
	full := string(theme(t)["hale.script"])
	for i, line := range strings.Split(full, "\n") {
		code, _, _ := strings.Cut(line, "# ")
		if m := regexp.MustCompile(`(^|[^\w.)\]])\.\d`).FindString(code); m != "" {
			t.Errorf("line %d: a number needs a digit before the point: %s", i+1, code)
		}
	}
	for _, pair := range []string{"{}", "()", "[]"} {
		if a, b := strings.Count(full, pair[:1]), strings.Count(full, pair[1:]); a != b {
			t.Errorf("%d of %s but %d of %s", a, pair[:1], b, pair[1:])
		}
	}
}

func TestTextsFit(t *testing.T) {
	f := theme(t)
	for _, s := range Sizes {
		right := s.px(560) - s.Ring() - s.px(26) // from the first letter to the end of the field
		keys := 0
		for _, k := range words.Keyboards {
			keys = max(keys, width(t, f, s.Dir+"/keys-"+k.Key+".png"))
		}
		for _, w := range words.Splash {
			for _, lang := range words.Langs {
				got, room := width(t, f, s.Dir+"/"+lang+"-"+w.Key+".png"), s.px(620)
				switch w.Look {
				case words.Label:
					room = right
				case words.Hint, words.Failed, words.Notice:
					room = right - keys - s.px(16)
				}
				if got > room {
					t.Errorf("%s in %s, size %s: %d px wide, there is room for %d", w.Key, lang, s.Dir, got, room)
				}
			}
		}
	}
}

// All of it is loaded into memory before the disk is there.
func TestThemeIsSmall(t *testing.T) {
	sum := 0
	for _, b := range theme(t) {
		sum += len(b)
	}
	if sum > 1<<20 {
		t.Errorf("the theme has %d kB", sum>>10)
	}
}

// The colours come from vendor/, which can be older than the brand itself.
func TestTokensAreUpToDate(t *testing.T) {
	now, err := os.ReadFile("../../../brand/tokens.json")
	if err != nil {
		t.Skip("the brand repository is not here")
	}
	if !bytes.Equal(now, brand.Raw()) {
		t.Error("vendor/ holds old tokens: run go mod vendor")
	}
}
