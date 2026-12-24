package menu

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Hale-Linux/boot/internal/words"
)

// configs returns everything we give GRUB to run.
func configs(t *testing.T) map[string]string {
	t.Helper()
	names, _ := filepath.Glob("../../grub/*.cfg")
	if len(names) != 3 {
		t.Fatalf("the configuration is %v", names)
	}
	out := map[string]string{}
	for _, name := range append(names, "look.cfg") {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(name)] = string(b)
	}
	return out
}

func TestScriptsAreValid(t *testing.T) {
	check, err := exec.LookPath("grub2-script-check")
	if err != nil {
		if check, err = exec.LookPath("grub-script-check"); err != nil {
			t.Skip("grub-script-check is not installed")
		}
	}
	for name, text := range configs(t) {
		c := exec.Command(check)
		c.Stdin = strings.NewReader(text)
		if out, err := c.CombinedOutput(); err != nil {
			t.Errorf("%s: %s", name, out)
		}
	}
}

// The configuration chooses a look by putting its name together.
func TestLooksExist(t *testing.T) {
	f := theme(t)
	found := regexp.MustCompile(`hale_menu=(\w+)`).FindAllStringSubmatch(configs(t)["hale.cfg"], -1)
	if len(found) < 2 {
		t.Fatalf("only %d kinds of menus", len(found))
	}
	for _, m := range found {
		for _, lang := range words.Langs {
			if f[m[1]+"-"+lang+".txt"] == nil {
				t.Errorf("there is no look %s-%s", m[1], lang)
			}
		}
	}
}

// step is one simple command, with the blocks it stands in.
type step struct {
	words  []string
	within []string // the conditions of the ifs around it
}

// steps takes a configuration apart. It knows as much of the language of GRUB as our files use. The second
// value tells for each line how many blocks are open after it.
func steps(t *testing.T, text string) (out []step, open []int) {
	t.Helper()
	var blocks []string
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			line = ""
		}
		line = strings.ReplaceAll(line, " { ", "; { ")
		if s, ok := strings.CutSuffix(line, " {"); ok {
			line = s + "; {"
		}
		for _, part := range strings.Split(line, ";") {
			for w := strings.Fields(part); len(w) > 0; {
				switch first := w[0]; first {
				case "if", "while":
					blocks = append(blocks, strings.Join(w[1:], " "))
				case "elif":
					blocks[len(blocks)-1] = strings.Join(w[1:], " ")
				case "for", "{":
					blocks = append(blocks, "")
				case "else":
					blocks[len(blocks)-1] = "not " + blocks[len(blocks)-1]
				case "fi", "done", "}":
					blocks = blocks[:len(blocks)-1]
				case "then", "do":
				default:
					out = append(out, step{w, append([]string(nil), blocks...)})
					w = nil
					continue
				}
				if w[0] == "for" {
					break
				}
				w = w[1:]
			}
		}
		open = append(open, len(blocks))
	}
	if len(blocks) != 0 {
		t.Fatalf("these blocks are not closed: %q", blocks)
	}
	return out, open
}

// The commands we use, and the only kind of computer they are there for. The signed GRUB for UEFI brings
// its own and loads no others with Secure Boot; without UEFI they are modules on the disk. GRUB takes a
// command that it does not have for true, so "if" would go the wrong way without a sound.
var commands = map[string]string{
	"[": "", "export": "", "function": "", "insmod": "", "loadfont": "", "menuentry": "", "normal": "", "save_env": "",
	"set": "", "sleep": "", "source": "", "terminal_output": "", "unset": "",
	"fwsetup": "efi", "keystatus": "pc",
}

func TestCommandsAreThereOnThisComputer(t *testing.T) {
	seen := map[string]bool{}
	for name, text := range configs(t) {
		all, _ := steps(t, text)
		if len(all) < 4 {
			t.Fatalf("%s: only %d commands", name, len(all))
		}
		for _, s := range all {
			platform, known := commands[s.words[0]]
			if !known {
				t.Errorf("%s: %q: is this command in the signed GRUB and in the modules for BIOS?", name, s.words)
			}
			if platform != "" {
				guard := regexp.MustCompile(`^\[ .*"\$\{grub_platform\}" = "` + platform + `"( -a .*)? \]$`)
				var asked bool
				for _, c := range s.within {
					asked = asked || guard.MatchString(c) && !strings.Contains(c, " -o ")
				}
				if !asked {
					t.Errorf("%s: %q is only there for %q, and nobody asks", name, s.words, platform)
				}
			}
			seen[s.words[0]] = true
		}
	}
	for name := range commands {
		if !seen[name] {
			t.Errorf("%s is not used", name)
		}
	}
}

// GRUB runs a statement as a whole or not at all. With a single one, no part of the file can work alone, and
// what is set at its end proves that its beginning was there too. Only a function cannot stand inside of it.
func TestSettingsAreOneStatement(t *testing.T) {
	text := configs(t)["hale.cfg"]
	all, open := steps(t, text)
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	var statements []string
	for i, before := 0, 0; i < len(open); before, i = open[i], i+1 {
		if before == 0 && lines[i] != "" && !strings.HasPrefix(lines[i], "#") {
			statements = append(statements, lines[i])
		}
	}
	if want := []string{`if [ "${hale_step}" = "start" ]; then`, "function load_video {"}; !slices.Equal(statements, want) {
		t.Errorf("the statements begin with %q", statements)
	}
	if !strings.Contains(text, "\nif [ \"${hale_step}\" = \"start\" ]; then\n  set hale_begun=start\n") {
		t.Error("it does not begin with hale_begun")
	}
	if !strings.Contains(text, "\n  set hale_done=\"${hale_begun}\"\nelif ") || strings.Count(text, "hale_done=") != 1 {
		t.Error("the first part does not end with hale_done")
	}
	harmless := []string{"[", "export", "function", "insmod", "keystatus", "save_env", "set", "sleep", "source", "unset"}
	for _, s := range all {
		if !slices.Contains(harmless, s.words[0]) {
			t.Errorf("%q could run alone when the beginning is lost", s.words)
		}
	}
}

// What stands in grub.cfg stays there for ever, so it must not hold what we may want to correct.
func TestPartThatNeverChangesIsSmall(t *testing.T) {
	for _, name := range []string{"05_hale.cfg", "30_uefi-firmware.cfg"} {
		all, _ := steps(t, configs(t)[name])
		if len(all) > 10 {
			t.Errorf("%s has %d commands", name, len(all))
		}
		for _, s := range all {
			if c := strings.Join(s.words, " "); strings.Contains(c, "hale_menu") || strings.Contains(c, "hale_look") || strings.Contains(c, "themes") {
				t.Errorf("%s: %q belongs into hale.cfg", name, c)
			}
		}
	}
}
