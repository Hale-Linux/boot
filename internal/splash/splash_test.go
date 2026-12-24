package splash

import (
	"bytes"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Hale-Linux/boot/internal/words"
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

// systemd asks in English, and in these words (systemd-cryptsetup and libsystemd-shared 262). Whoever types the
// PIN of the disk into a security key locks that key after a few times.
func TestQuestionsOfSystemd(t *testing.T) {
	_, kinds, _ := strings.Cut(script, "fun Kind (prompt)")
	kinds, _, _ = strings.Cut(kinds, "\n}")
	rules := regexp.MustCompile(`if \((.+)\) return "([a-z-]+)";`).FindAllStringSubmatch(kinds, -1)
	kind := func(question string) string {
		for _, rule := range rules {
			for _, has := range regexp.MustCompile(`Has \(prompt, "([^"]+)"\)`).FindAllStringSubmatch(rule[1], -1) {
				if strings.Contains(question, has[1]) {
					return rule[2]
				}
			}
		}
		return ""
	}
	for question, want := range map[string]string{
		"Please enter passphrase for disk root (luks-1):":                           "password",
		"Please enter recovery key for disk root (luks-1):":                         "recovery-key",
		"Please enter passphrase or recovery key for disk root (luks-1):":           "password-or-key",
		"Please enter passphrase for disk root (luks-1) (verification):":            "password",
		"Please enter TPM2 PIN:":                                                    "pin",
		"Please enter LUKS2 token PIN:":                                             "key-pin",
		"Please enter security token PIN:":                                          "key-pin",
		"Please enter security token PIN (remaining attempts before lock-out: 3):":  "key-pin",
		"Please enter PIN for security token 'x' in order to unlock disk (try #2):": "key-pin",
		"What is your name?":                                                        "",
	} {
		if got := kind(question); got != want {
			t.Errorf("%q asks for %q, the screen says %q", question, want, got)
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

// The colours, the ring and the sky come from vendor/, which can be older than the brand itself. Go looks at the
// list of modules there and never at the files.
func TestCopyOfTheBrandIsUpToDate(t *testing.T) {
	const here, there = "../../vendor/github.com/Hale-Linux/brand", "../../../brand"
	if _, err := os.Stat(there + "/go.mod"); err != nil {
		t.Skip("the brand repository is not next to this one, so its copy was not compared")
	}
	old := func(name string) { t.Errorf("vendor/ is older than ../brand/%s: run go mod vendor", name) }
	err := filepath.WalkDir(here, func(path string, e fs.DirEntry, err error) error {
		name, _ := filepath.Rel(here, path)
		if err != nil {
			return err
		}
		if e.IsDir() { // a file that is new there is missing here
			mine, _ := filepath.Glob(path + "/*.go")
			theirs, _ := filepath.Glob(filepath.Join(there, name, "*.go"))
			theirs = slices.DeleteFunc(theirs, func(f string) bool { return strings.HasSuffix(f, "_test.go") })
			if len(mine) > 0 && len(mine) != len(theirs) {
				old(name)
			}
			return nil
		}
		if e.Name() == "Makefile" || e.Name() == "README.md" || e.Name() == ".gitignore" { // not part of the program
			return nil
		}
		mine, err := os.ReadFile(path)
		if theirs, none := os.ReadFile(filepath.Join(there, name)); none != nil || !bytes.Equal(mine, theirs) {
			old(name)
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
}
