package menu

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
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

func TestEveryPictureIsThereAndUsed(t *testing.T) {
	f := theme(t)
	used := map[string]bool{}
	for _, look := range Themes {
		for _, m := range regexp.MustCompile(`"([\w*-]+)\.png"`).FindAllStringSubmatch(string(f[look.Name+".txt"]), -1) {
			name, pieces := strings.CutSuffix(m[1], "_*")
			found := f[name+".png"] != nil
			for file := range f {
				if pieces && strings.HasPrefix(file, name+"_") {
					found, used[file] = true, true
				}
			}
			used[name+".png"] = true
			if !found {
				t.Errorf("%s.txt names %s, which is missing", look.Name, m[1])
			}
		}
	}
	for file := range f {
		if strings.HasSuffix(file, ".png") && !strings.HasPrefix(file, "icons/") && !used[file] {
			t.Errorf("%s is never shown", file)
		}
	}
	for _, e := range words.Medium {
		if f["icons/"+e.Key+".png"] == nil {
			t.Errorf("the entry %s has no picture", e.Key)
		}
	}
}

// The smallest screens have 600 lines. Two versions of Hale, the firmware and another system have to fit.
func TestEntriesFitOnSmallScreens(t *testing.T) {
	const height = 600
	f := theme(t)
	for _, look := range Themes {
		_, list, _ := strings.Cut(string(f[look.Name+".txt"]), "+ boot_menu {")
		number := func(pattern string) (out []int) {
			for _, s := range regexp.MustCompile(pattern).FindStringSubmatch(list)[1:] {
				n, _ := strconv.Atoi(s)
				out = append(out, n)
			}
			return out
		}
		top, high := number(`top = (\d+)%\+(\d+)`), number(`height = (\d+)%-(\d+)`)
		room := high[0]*height/100 - high[1]
		if end := top[0]*height/100 + top[1] + room; end > height-48 {
			t.Errorf("%s: the list ends at %d, on the hint", look.Name, end)
		}
		row := number(`item_height = (\d+)`)[0] + number(`item_spacing = (\d+)`)[0]
		want := 4
		if look.Title == "" {
			want = 3
		}
		if n := (room + number(`item_spacing = (\d+)`)[0] - 2*corner) / row; n < want {
			t.Errorf("%s: room for %d entries, there can be %d", look.Name, n, want)
		}
	}
}

func TestTextOnTheSelectedRowCanBeRead(t *testing.T) {
	m := brand.Load().Moods.Night
	for name, c := range map[string]brand.Color{"text": m.Text, "text3": m.Text3} {
		if got := brand.Contrast(c, m.Hover); got < 4.5 {
			t.Errorf("%s on a selected row: %.2f", name, got)
		}
	}
}

// font reads the name and the letters of a font in GRUB's format.
func font(t *testing.T, b []byte) (name string, has map[rune]bool) {
	t.Helper()
	has = map[rune]bool{}
	for len(b) >= 8 {
		kind, size := string(b[:4]), binary.BigEndian.Uint32(b[4:])
		if kind == "DATA" || int(size) > len(b)-8 {
			break
		}
		body := b[8 : 8+size]
		switch kind {
		case "NAME":
			name = strings.TrimRight(string(body), "\x00")
		case "CHIX":
			for ; len(body) >= 9; body = body[9:] {
				has[rune(binary.BigEndian.Uint32(body))] = true
			}
		}
		b = b[8+size:]
	}
	return name, has
}

func TestFonts(t *testing.T) {
	f := theme(t)
	for file, want := range map[string]string{"hale.pf2": TextFont, "mono.pf2": MonoFont} {
		name, has := font(t, f[file])
		if name != want {
			t.Errorf("%s calls itself %q, the theme asks for %q", file, name, want)
		}
		for _, r := range "Aaz09 .,:;'’/()çÇğĞıİöÖşŞüÜâéäßñ–…" {
			if !has[r] {
				t.Errorf("%s has no %q", file, r)
			}
		}
	}
}

func TestScriptsAreValid(t *testing.T) {
	check, err := exec.LookPath("grub2-script-check")
	if err != nil {
		if check, err = exec.LookPath("grub-script-check"); err != nil {
			t.Skip("grub-script-check is not installed")
		}
	}
	files, _ := filepath.Glob("../../grub/*.cfg")
	if len(files) < 2 {
		t.Fatal("no configuration found")
	}
	for _, file := range append(files, "look.cfg") {
		if out, err := exec.Command(check, file).CombinedOutput(); err != nil {
			t.Errorf("%s: %s", file, out)
		}
	}
}

// The configuration chooses a look by putting its name together.
func TestLooksExist(t *testing.T) {
	cfg, err := os.ReadFile("../../grub/05_hale.cfg")
	if err != nil {
		t.Fatal(err)
	}
	f := theme(t)
	for _, m := range regexp.MustCompile(`hale_menu=(\w+)`).FindAllStringSubmatch(string(cfg), -1) {
		for _, lang := range words.Langs {
			if f[m[1]+"-"+lang+".txt"] == nil {
				t.Errorf("there is no look %s-%s", m[1], lang)
			}
		}
	}
}
