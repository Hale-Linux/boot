// Package tests runs the shell parts against a system that is only pretended.
package tests

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type system struct {
	t    *testing.T
	root string
}

// pretend makes a system of these files. The programs the scripts call only write down how they were called.
func pretend(t *testing.T, files map[string]string) system {
	t.Helper()
	s := system{t, t.TempDir()}
	for name, text := range files {
		s.write(name, text, 0o644)
	}
	for _, name := range []string{"plymouth", "mount", "sync", "udevadm"} {
		s.write("bin/"+name, "#!/bin/sh\necho \""+name+" $*\" >> \"$HALE_ROOT/calls\"\n[ ! -e \"$HALE_ROOT/no-$1\" ]\n", 0o755)
	}
	s.write("bin/mountpoint", "#!/bin/sh\n[ -e \"$HALE_ROOT/separate\" ]\n", 0o755)
	s.write("bin/systemctl", `#!/bin/sh
case $* in
    show*Job*) cat "$HALE_ROOT/job" 2>/dev/null ;;
    "is-active --quiet graphical.target") [ "$(cat "$HALE_ROOT/up")" -le "$(cat "$HALE_ROOT/clock")" ] ;;
    *) echo "systemctl $*" >> "$HALE_ROOT/calls" ;;
esac
`, 0o755)
	s.write("bin/grub2-editenv", `#!/bin/sh
case $2 in
    create) echo '# GRUB Environment Block' > "$1" ;;
    list) grep -q '^# GRUB Environment Block' "$1" ;;
    set) echo "$(cat "$HALE_ROOT/clock") $3" >> "$HALE_ROOT/noted"
         grep -q '^# GRUB Environment Block' "$1" && echo "$3" >> "$1" ;;
esac
`, 0o755)
	s.time()
	return s
}

func (s system) write(name, text string, mode os.FileMode) {
	s.t.Helper()
	path := filepath.Join(s.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		s.t.Fatal(err)
	}
}

func (s system) read(name string) string {
	b, _ := os.ReadFile(filepath.Join(s.root, name))
	return string(b)
}

func (s system) run(program string, args ...string) (code int) {
	s.t.Helper()
	os.Remove(filepath.Join(s.root, "calls"))
	c := exec.Command("../libexec/"+program, args...)
	c.Env = []string{"HALE_ROOT=" + s.root, "PATH=" + s.root + "/bin:/usr/bin:/bin", "TZ=Europe/Istanbul", "TMPDIR=" + s.t.TempDir()}
	err := c.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	} else if err != nil {
		s.t.Fatal(err)
	}
	return 0
}

// told lists what the boot screen was told.
func (s system) told() string {
	var out []string
	for _, l := range strings.Split(s.read("calls"), "\n") {
		if m, ok := strings.CutPrefix(l, "plymouth display-message --text=hale:"); ok {
			out = append(out, m)
		}
	}
	return strings.Join(out, " ")
}

func TestGreet(t *testing.T) {
	for _, c := range []struct{ name, arguments, locale, console, want string }{
		{"disk password of a Turkish computer", "quiet splash rd.locale.LANG=tr_TR.UTF-8 rd.vconsole.keymap=tr plymouth.use-legacy-input", "", "KEYMAP=us\n", "lang=tr keys=tr"},
		{"F keyboard", `rd.locale.LANG="tr_TR.UTF-8" rd.vconsole.keymap=tr-f plymouth.use-legacy-input`, "", "", "lang=tr keys=tr-f"},
		{"old name", "locale.LANG=de_DE.UTF-8 vconsole.keymap=de-latin1 plymouth.use-legacy-input", "", "", "lang=en keys=de"},
		{"without the argument Plymouth types English", "rd.vconsole.keymap=tr rd.locale.LANG=tr_TR.UTF-8", "", "KEYMAP=tr\n", "lang=tr keys=us"},
		{"the keyboard tells the language", "rd.vconsole.keymap=trq plymouth.use-legacy-input", "", "", "lang=tr keys=tr"},
		{"the language is stronger", "rd.vconsole.keymap=trq rd.locale.LANG=en_US.UTF-8 plymouth.use-legacy-input", "", "", "lang=en keys=tr"},
		{"layout of the desktop", "", "", "KEYMAP=\"trq\"\nXKBLAYOUT=\"tr,us\"\nXKBVARIANT=\"f,\"", "keys=tr-f"},
		{"the file in the initramfs is not about this computer", "", "LANG=tr_TR.UTF-8\n", "", "keys=us"},
		{"the last argument counts", "locale.LANG=en_US.UTF-8 locale.LANG=tr_TR.UTF-8", "", "", "lang=tr keys=us"},
	} {
		s := pretend(t, map[string]string{"proc/cmdline": c.arguments + "\n", "etc/initrd-release": ""})
		if c.locale != "" {
			s.write("etc/locale.conf", c.locale, 0o644)
		}
		if c.console != "" {
			s.write("etc/vconsole.conf", c.console, 0o644)
		}
		if code := s.run("hale-splash", "greet"); code != 0 || s.told() != c.want {
			t.Errorf("%s: %q, want %q (exit %d)", c.name, s.told(), c.want, code)
		}
	}
}

func TestLanguageOfTheSystem(t *testing.T) {
	for locale, want := range map[string]string{"LANG=tr_TR.UTF-8": "lang=tr", "LC_TIME=tr_TR.UTF-8\nLANG=\"en_GB.UTF-8\"\n": "lang=en", "LANG=tr\n": "lang=tr", "": ""} {
		s := pretend(t, map[string]string{"proc/cmdline": "rd.locale.LANG=de_DE.UTF-8 quiet\n", "etc/locale.conf": locale, "var/lib/hale/boot/started": ""})
		if s.run("hale-splash", "language"); s.told() != want {
			t.Errorf("%q: %q, want %q", locale, s.told(), want)
		}
	}
}

// On the first start the settings are still those of the image: "This happens only once" came in English.
func TestLanguageOfTheFirstStart(t *testing.T) {
	for arguments, want := range map[string]string{
		"rd.locale.LANG=tr_TR.UTF-8": "lang=tr state=preparing", "rd.locale.LANG=de_DE.UTF-8": "lang=en state=preparing",
		"rd.locale.LANG=tr_TR.UTF-8 locale.LANG=en_US.UTF-8": "lang=en state=preparing", "quiet": "lang=en state=preparing",
	} {
		s := pretend(t, map[string]string{"proc/cmdline": arguments + "\n", "etc/locale.conf": "LANG=en_US.UTF-8\n"})
		if code := s.run("hale-splash", "state", "preparing"); code != 0 || s.told() != want {
			t.Errorf("%s: %q, want %q (exit %d)", arguments, s.told(), want, code)
		}
	}
}

// The boot screen forgets the language when it begins anew, and can read only pictures.
func TestLanguageIsLeftForTheNextTime(t *testing.T) {
	const dot, mark = "usr/share/plymouth/themes/hale/m/dot.png", "run/plymouth/hale-tr.png"
	script, err := os.ReadFile("../internal/splash/hale.script")
	if err != nil || !strings.Contains(string(script), `Image ("`+strings.Repeat("../", 5)+mark+`")`) {
		t.Error("the script looks somewhere else")
	}
	s := pretend(t, map[string]string{"proc/cmdline": "\n", "etc/locale.conf": "LANG=tr_TR.UTF-8\n", dot: "picture", "run/plymouth/pid": ""})
	if code := s.run("hale-splash", "language"); code != 0 || s.read(mark) != "picture" {
		t.Errorf("Turkish: %q (exit %d)", s.read(mark), code)
	}
	s.write("etc/locale.conf", "LANG=en_US.UTF-8\n", 0o644)
	if code := s.run("hale-splash", "language"); code != 0 || s.read(mark) != "" {
		t.Errorf("English: %q (exit %d)", s.read(mark), code)
	}
}

func TestStateAndProgress(t *testing.T) {
	s := pretend(t, map[string]string{"proc/cmdline": "\n", "etc/locale.conf": "LANG=tr_TR.UTF-8\n"})
	for _, c := range []struct {
		args []string
		want string
		code int
	}{
		{[]string{"state", "updating"}, "lang=tr state=updating", 0},
		{[]string{"state", "start"}, "lang=tr state=start", 0},
		{[]string{"state", "failed"}, "lang=tr state=failed", 0},
		{[]string{"state", "dancing"}, "", 64},
		{[]string{"progress", "42"}, "progress=42", 0},
		{[]string{"progress", "100"}, "progress=100", 0},
		{[]string{"progress", "101"}, "", 64},
		{[]string{"progress", "-1"}, "", 64},
		{[]string{"progress"}, "", 64},
		{[]string{"greet", "x"}, "", 64},
		{nil, "", 64},
	} {
		if code := s.run("hale-splash", c.args...); code != c.code || s.told() != c.want {
			t.Errorf("%v: %q and exit %d, want %q and %d", c.args, s.told(), code, c.want, c.code)
		}
	}
}

func TestLeave(t *testing.T) {
	const done = "udevadm settle --timeout=10\nplymouth display-message --text=hale:state=done\nplymouth pause-progress\nplymouth deactivate\n"
	for _, c := range []struct{ job, want string }{
		{"214\n", done + "systemctl start --no-block hale-splash-keep.service\n"},
		{"\n", "plymouth quit\n"},
		{"", "plymouth quit\n"},
	} {
		s := pretend(t, map[string]string{"proc/cmdline": "\n", "job": c.job})
		if code := s.run("hale-splash", "leave"); code != 0 || s.read("calls") != c.want {
			t.Errorf("job %q: %q and exit %d, want %q", c.job, s.read("calls"), code, c.want)
		}
	}
	s := pretend(t, map[string]string{"proc/cmdline": "\n", "job": "214\n", "no-deactivate": ""})
	if s.run("hale-splash", "leave"); s.read("calls") != done+"plymouth quit\n" {
		t.Errorf("a boot screen that does not let go is told %q", s.read("calls"))
	}
}

// Every program a unit starts has to be installed, and every unit has to be used.
func TestUnits(t *testing.T) {
	make, err := os.ReadFile("../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	scripts, _ := os.ReadFile("../libexec/hale-splash")
	units, _ := filepath.Glob("../systemd/*")
	if len(units) < 6 {
		t.Fatalf("only %d units", len(units))
	}
	for _, path := range units {
		b, _ := os.ReadFile(path)
		name := filepath.Base(path)
		for _, line := range strings.Split(string(b), "\n") {
			key, value, ok := strings.Cut(line, "=")
			if ok && strings.HasPrefix(key, "Exec") && value != "" {
				program := strings.Fields(strings.TrimLeft(value, "-"))[0]
				if own, ok := strings.CutPrefix(program, "/usr/libexec/hale/"); ok {
					if i, err := os.Stat("../libexec/" + own); err != nil || i.Mode()&0o111 == 0 {
						t.Errorf("%s starts %s, which is missing", name, own)
					}
				}
			} else if line != "" && !ok && !strings.HasPrefix(line, "[") && !strings.HasPrefix(line, "#") {
				t.Errorf("%s: %q", name, line)
			}
		}
		if !strings.Contains(string(make)+string(scripts), name) {
			t.Errorf("nothing starts %s", name)
		}
	}
}
