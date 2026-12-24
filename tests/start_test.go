package tests

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// These tests start computers in an emulator, see "make starts". Each disk holds the modules of GRUB for
// both kinds of computers, as every installed one does.

const patience = 5 * time.Minute // emulated computers are slow when the real one is busy

var languages = map[firmware]string{bios: "tr_TR.UTF-8", uefi: "tr_TR.UTF-8", secure: "en_US.UTF-8"}

func everywhere(t *testing.T, name string, test func(t *testing.T, name string, f firmware)) {
	for _, f := range []firmware{bios, uefi, secure} {
		t.Run(string(f), func(t *testing.T) {
			tree(t)
			t.Parallel()
			test(t, name+"-"+string(f), f)
		})
	}
}

// quiet expects that a version starts and that no menu is there before, neither ours nor a plain one.
func (m *machine) quiet(version int) {
	m.t.Helper()
	seen := other
	m.reaches("a start", patience, func() bool {
		if s := m.look(); s != other {
			seen = s
			m.keep()
			return true
		}
		return m.started() != 0
	})
	if seen != other || strings.Contains(m.said(), "GNU GRUB") {
		m.t.Fatalf("%s: there is a menu: %q\n%s", m.name, seen, m.said())
	}
	m.runs(version)
}

func (m *machine) runs(version int) {
	m.t.Helper()
	at := m.reaches("a start", patience, func() bool { return m.started() != 0 })
	if got := m.started(); got != version {
		m.t.Errorf("%s: version %d starts, not %d", m.name, got, version)
	}
	m.t.Logf("%s: version %d after %.1f s", m.name, m.started(), at.Seconds())
}

func (m *machine) saysNoErrors() {
	m.t.Helper()
	if text := m.said(); strings.Contains(text, "error: ") {
		m.t.Errorf("%s: there are errors on the screen:\n%s", m.name, text)
	}
}

// failed notes that the last start did not reach the login screen.
func (s system) failed() system {
	s.t.Helper()
	do(s.t, s.root+"/bin/grub2-editenv", s.root+"/boot/grub2/grubenv", "set", "boot_success=0")
	return s
}

func TestNormalStart(t *testing.T) {
	everywhere(t, "normal", func(t *testing.T, name string, f firmware) {
		disk := installed(t, languages[f]).disk()
		m := start(t, name, f, disk)
		m.quiet(2)
		m.saysNoErrors()
		if env := remembered(t, disk); !strings.Contains(env, "\nboot_success=0\n") {
			t.Errorf("this start is not noted: %q", env)
		}
	})
}

func TestStartAfterAFailedOne(t *testing.T) {
	everywhere(t, "failed", func(t *testing.T, name string, f firmware) {
		m := start(t, name, f, installed(t, languages[f]).failed().disk())
		shown := m.reaches("the menu", patience, func() bool { return m.look() == broken })
		time.Sleep(time.Second)
		m.look()
		m.keep()
		begun := m.reaches("a start", patience, func() bool { return m.started() != 0 })
		if m.started() != 2 || begun-shown < 5*time.Second {
			t.Errorf("version %d starts after %v", m.started(), begun-shown)
		}
		m.saysNoErrors()
	})
}

// Another system and the settings of the computer are started from our menu too. That was no start of ours, so the
// next menu must not say that it did not finish, and must not come at all where there is nothing to choose.
func TestStartOfSomethingElse(t *testing.T) {
	everywhere(t, "else", func(t *testing.T, name string, f firmware) {
		for _, c := range []struct {
			name, custom, once string
			next               screen
		}{
			// As the installer writes it, only that there is more time and that this Windows does nothing but switch
			// the computer on again.
			{"windows", "set timeout=90\nmenuentry 'Windows' {\n  reboot\n}\n", "", whole},
			{"settings", "", "menu_show_once_timeout=90", other},
		} {
			if c.custom == "" && f == bios {
				continue // it has no settings that GRUB could open
			}
			s := installed(t, languages[f])
			if c.custom != "" {
				s.write("boot/grub2/custom.cfg", c.custom, 0o644)
			} else {
				do(t, s.root+"/bin/grub2-editenv", s.root+"/boot/grub2/grubenv", "set", c.once)
			}
			disk := s.disk()
			m := start(t, name+"-"+c.name, f, disk)
			m.reaches("the menu", patience, func() bool { return m.look() == whole })
			m.tap("end")
			m.leave("ret")
			// Without Secure Boot the firmware keeps what it was told on the disk here, and would open its settings again.
			exec.Command("mdel", "-i", fmt.Sprintf("%s@@%d", disk, 2*mib), "::/NvVars").Run()

			m = start(t, name+"-"+c.name+"-again", f, disk)
			if c.next == other {
				m.quiet(2)
			} else {
				m.reaches("the menu", patience, func() bool { return m.look() != other })
				if got := m.look(); got != c.next {
					t.Errorf("%s: the menu is %q", m.name, got)
				}
				m.keep()
				m.tap("ret")
				m.runs(2)
			}
			if env := remembered(t, disk); !strings.Contains(env, "\nboot_success=0\n") {
				t.Errorf("%s: this start is not noted: %q", m.name, env)
			}
		}
	})
}

func TestVeryFirstStartFailed(t *testing.T) {
	everywhere(t, "alone", func(t *testing.T, name string, f firmware) {
		s := installed(t, languages[f]).failed()
		os.Remove(s.root + "/boot/loader/entries/ostree-2.conf")
		if code := s.run("hale-boot-menu", "titles"); code != 0 {
			t.Fatalf("hale-boot-menu titles: exit %d", code)
		}
		m := start(t, name, f, s.disk())
		m.reaches("the menu", patience, func() bool { return m.look() == broken })
		time.Sleep(time.Second)
		m.look()
		m.keep()
		m.tap("ret")
		m.runs(1)
		m.saysNoErrors()
	})
}

func TestEscape(t *testing.T) {
	everywhere(t, "escape", func(t *testing.T, name string, f firmware) {
		m := start(t, name, f, installed(t, languages[f]).disk())
		m.reaches("the boot loader", patience, func() bool {
			return strings.Contains(m.said(), "BdsDxe: starting") || strings.Contains(m.said(), "Booting from Hard Disk")
		})
		m.reaches("the menu", patience, func() bool { m.press("esc", true); return m.look() == whole })
		for range 20 { // nobody lets go right away, and all of this waits for GRUB in a queue
			for range 3 {
				m.press("esc", true)
			}
			time.Sleep(100 * time.Millisecond)
			if m.look() != whole {
				m.keep()
				t.Fatal("the menu does not stay")
			}
		}
		m.press("esc", false)
		m.keep()
		m.tap("down")
		m.look()
		m.name += "-down"
		m.keep()
		m.tap("ret")
		m.runs(1)
		m.saysNoErrors()
	})
}

// The first computers have all of the settings in grub.cfg, where nobody can correct them. They go on
// starting with everything hale-boot-menu brings them now.
func TestFirstComputers(t *testing.T) {
	first := func(t *testing.T, f firmware) system {
		s := installed(t, languages[f])
		s.grubcfg("testdata/first-05_hale.cfg", "testdata/first-30_uefi-firmware.cfg")
		return s
	}
	t.Run("normal", func(t *testing.T) {
		everywhere(t, "first-normal", func(t *testing.T, name string, f firmware) {
			m := start(t, name, f, first(t, f).disk())
			if f != secure {
				m.quiet(2)
				return
			}
			// GRUB loads no modules here, so it has no keystatus, and the first grub.cfg did not know that.
			m.reaches("the menu", patience, func() bool { return m.look() == whole })
			m.runs(2)
		})
	})
	t.Run("failed", func(t *testing.T) {
		everywhere(t, "first-failed", func(t *testing.T, name string, f firmware) {
			m := start(t, name, f, first(t, f).failed().disk())
			m.reaches("the menu", patience, func() bool { return m.look() == broken })
			m.runs(2)
		})
	})
}

// The entries with the better titles are used only while they are as old as those of ostree. Here they
// have an argument more, which tells which ones GRUB took.
func TestTitlesCountWhileTheyFit(t *testing.T) {
	tree(t)
	const theirs, ours = "boot/loader/entries", "boot/grub2/hale/entries"
	age := func(s system, name string, by time.Duration) {
		at := s.stat(name).ModTime().Add(by)
		if err := os.Chtimes(filepath.Join(s.root, name), at, at); err != nil {
			s.t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		change  func(system)
		version int
		fit     bool
	}{
		"same":        {func(system) {}, 2, true},
		"later":       {func(s system) { age(s, theirs+"/ostree-1.conf", time.Second) }, 2, false},
		"earlier":     {func(s system) { age(s, theirs+"/ostree-2.conf", -time.Second) }, 2, false},
		"other-place": {func(s system) { age(s, theirs, time.Second) }, 2, false},
		"none":        {func(s system) { os.RemoveAll(s.root + "/boot/grub2/hale") }, 2, false},
		"one-missing": {func(s system) {
			at := s.stat(ours).ModTime()
			os.Remove(filepath.Join(s.root, ours, "ostree-1.conf"))
			os.Chtimes(filepath.Join(s.root, ours), at, at)
		}, 2, false},
		"update": {func(s system) {
			s.write(theirs+"/ostree-3.conf", strings.ReplaceAll(s.read(theirs+"/ostree-2.conf"), "hale.version=2", "hale.version=3"), 0o644)
			age(s, theirs, time.Second)
		}, 3, false},
	} {
		for _, f := range []firmware{bios, uefi} {
			t.Run(name+"/"+string(f), func(t *testing.T) {
				t.Parallel()
				s := installed(t, languages[f]).failed()
				for _, file := range []string{"/ostree-1.conf", "/ostree-2.conf"} {
					at := s.stat(ours + file).ModTime()
					s.write(ours+file, strings.ReplaceAll(s.read(ours+file), "hale.version=", "hale.ours hale.version="), 0o644)
					os.Chtimes(filepath.Join(s.root, ours+file), at, at)
				}
				c.change(s)
				m := start(t, "titles-"+name+"-"+string(f), f, s.disk())
				m.reaches("the menu", patience, func() bool { return m.look() == broken })
				m.keep()
				m.tap("ret")
				m.runs(c.version)
				if got := strings.Contains(m.said(), "hale.ours"); got != c.fit {
					t.Errorf("%s: ours are used: %v", m.name, got)
				}
				m.saysNoErrors()
			})
		}
	}
}

// damage replaces a file in /boot, or removes it.
func (s system) damage(name string, how func(string) string) system {
	s.t.Helper()
	old := s.read("boot/grub2/" + name)
	if err := os.Remove(filepath.Join(s.root, "boot/grub2", name)); err != nil {
		s.t.Fatal(err)
	}
	if how != nil {
		s.write("boot/grub2/"+name, how(old), 0o644)
	}
	return s
}

func garbage(string) string {
	b := make([]byte, 3000)
	for i, x := 0, uint32(45); i < len(b); i++ {
		x = x*1664525 + 1013904223
		b[i] = byte(x >> 23)
	}
	return string(b)
}

func zeros(from, to int) func(string) string {
	return func(s string) string {
		if from < 0 {
			from, to = len(s)+from, len(s)
		}
		return s[:from] + strings.Repeat("\x00", to-from) + s[to:]
	}
}

// Whatever became of hale.cfg, the computer starts, and without a menu.
func TestDamagedSettings(t *testing.T) {
	tree(t)
	for name, how := range map[string]func(string) string{
		"missing":   nil,
		"empty":     func(string) string { return "" },
		"cut":       func(s string) string { return s[:len(s)*2/3] },
		"cut-late":  func(s string) string { return s[:len(s)-4] },
		"garbage":   garbage,
		"no-start":  func(s string) string { return zeros(0, strings.Index(s, "  if [ -z \"${hale_menu}\" ]"))(s) },
		"no-middle": zeros(2048, 3072),
		"no-end":    zeros(-1024, 0),
		"others":    func(string) string { return "menuentry 'Something else' {\n  halt\n" },
	} {
		for _, f := range []firmware{bios, uefi} {
			t.Run(name+"/"+string(f), func(t *testing.T) {
				t.Parallel()
				m := start(t, "settings-"+name+"-"+string(f), f, installed(t, languages[f]).damage("hale.cfg", how).disk())
				m.quiet(2)
			})
		}
	}
}

// Nor does it wait when nothing can be noted. GRUB stops for ten seconds after an error in what an entry runs.
func TestStartWithoutMemory(t *testing.T) {
	everywhere(t, "memory", func(t *testing.T, name string, f firmware) {
		for _, c := range []string{"garbage", "read-only"} {
			// Without a look GRUB writes letters, and those can be read here.
			s := installed(t, languages[f]).damage("themes/hale/look.cfg", nil)
			s.write("boot/grub2/custom.cfg", "set timeout=1\n", 0o644)
			how := "format=raw,if=virtio,file="
			if c == "garbage" {
				s.damage("grubenv", garbage)
			} else {
				how = "readonly=on," + how
			}
			m := start(t, name+"-"+c, f, "-drive", how+s.disk())
			m.runs(2)
			if strings.Contains(m.said(), "Press any key") {
				t.Errorf("%s: it waits:\n%s", m.name, m.said())
			}
		}
	})
}

// A menu that cannot be drawn must not hold the computer either.
func TestDamagedLooks(t *testing.T) {
	tree(t)
	half := func(s string) string { return s[:len(s)/2] }
	for name, c := range map[string]struct {
		file string
		how  func(string) string
	}{
		"no-look":     {"look.cfg", nil},
		"cut-look":    {"look.cfg", half},
		"late-look":   {"look.cfg", zeros(0, 512)},
		"no-theme":    {"failed-tr.txt", nil},
		"cut-theme":   {"failed-tr.txt", half},
		"cut-picture": {"background.png", half},
		"no-picture":  {"broken.png", garbage},
		"no-font":     {"hale.pf2", nil},
	} {
		for _, f := range []firmware{bios, uefi} {
			t.Run(name+"/"+string(f), func(t *testing.T) {
				t.Parallel()
				m := start(t, "looks-"+name+"-"+string(f), f, installed(t, languages[f]).failed().damage("themes/hale/"+c.file, c.how).disk())
				m.runs(2)
			})
		}
	}
}
