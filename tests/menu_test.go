package tests

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const blockSignature = "# GRUB Environment Block"

func menuFiles() map[string]string {
	return map[string]string{
		"usr/share/grub/hale.cfg":                      "new settings",
		"usr/share/grub/themes/hale/look.cfg":          "new",
		"usr/share/grub/themes/hale/icons/install.png": "picture",
		"etc/locale.conf":                              "LANG=\"tr_TR.UTF-8\"\n",
	}
}

func TestGoodStart(t *testing.T) {
	s := pretend(t, menuFiles())
	s.write("separate", "", 0o644)
	s.write("boot/grub2/themes/hale/look.cfg", "old", 0o644)
	s.write("boot/grub2/themes/hale/gone.png", "old", 0o644)
	s.write("boot/grub2/hale.cfg", "old settings", 0o644)
	if code := s.run("hale-boot-menu", "good"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if s.read("boot/grub2/themes/hale/look.cfg") != "new" || s.read("boot/grub2/themes/hale/icons/install.png") != "picture" || s.read("boot/grub2/themes/hale/gone.png") != "" {
		t.Error("the look was not replaced")
	}
	if got := s.read("boot/grub2/hale.cfg"); got != "new settings" {
		t.Errorf("hale.cfg: %q", got)
	}
	for _, place := range []string{"boot/grub2/*", "boot/grub2/themes/*"} {
		left, _ := filepath.Glob(filepath.Join(s.root, place))
		for _, name := range left {
			if strings.HasSuffix(name, ".new") || strings.HasSuffix(name, ".old") {
				t.Errorf("left behind: %s", name)
			}
		}
	}
	if env := s.read("boot/grub2/grubenv"); env != blockSignature+"\nboot_success=1\nhale_lang=tr\n" {
		t.Errorf("GRUB is told %q", env)
	}
	if !strings.Contains(s.read("calls"), "mount -o remount,rw "+s.root+"/boot") {
		t.Error("/boot was not made writable")
	}
	if _, err := os.Stat(s.root + "/var/lib/hale/boot/started"); err != nil {
		t.Error("the first start was not written down")
	}

	// Nothing to do the second time, so both are left alone.
	before := []os.FileInfo{s.stat("boot/grub2/hale.cfg"), s.stat("boot/grub2/themes/hale")}
	if code := s.run("hale-boot-menu", "good"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	for i, name := range []string{"boot/grub2/hale.cfg", "boot/grub2/themes/hale"} {
		if !os.SameFile(before[i], s.stat(name)) {
			t.Errorf("%s was written again", name)
		}
	}
}

func (s system) stat(name string) os.FileInfo {
	s.t.Helper()
	i, err := os.Stat(filepath.Join(s.root, name))
	if err != nil {
		s.t.Fatal(err)
	}
	return i
}

// Every file has to be on the disk before it takes the place of the old one.
func TestNothingIsHalfWritten(t *testing.T) {
	s := pretend(t, menuFiles())
	s.write("boot/grub2/hale.cfg", "old settings", 0o644)
	s.write("bin/mv", "#!/bin/sh\necho \"mv $*\" >> \"$HALE_ROOT/calls\"\nexec /usr/bin/mv \"$@\"\n", 0o755)
	if code := s.run("hale-boot-menu", "good"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	calls := strings.ReplaceAll(s.read("calls"), s.root+"/boot/grub2/", "")
	for _, name := range []string{"hale.cfg", "themes/hale"} {
		want := fmt.Sprintf("sync -f %[1]s.new\nmv %[1]s.new %[1]s\nsync -f %[1]s\n", name)
		if !strings.Contains(calls, want) {
			t.Errorf("%s: wanted\n%sin\n%s", name, want, calls)
		}
	}
}

// What GRUB remembers can be damaged as well. A computer must not show the menu for ever because of it.
func TestDamagedMemory(t *testing.T) {
	for _, env := range []string{"", "\x00\x00\x00\x00", "garbage\n"} {
		s := pretend(t, menuFiles())
		s.write("boot/grub2/grubenv", env, 0o644)
		if code := s.run("hale-boot-menu", "good"); code != 0 {
			t.Errorf("%q: exit %d", env, code)
		}
		if got := s.read("boot/grub2/grubenv"); got != blockSignature+"\nboot_success=1\nhale_lang=tr\n" {
			t.Errorf("%q became %q", env, got)
		}
	}
}

// A full /boot is no reason to say that the start failed.
func TestNoRoomForTheLooks(t *testing.T) {
	s := pretend(t, menuFiles())
	s.write("boot/grub2/grub.cfg", "", 0o644)
	s.write("bin/cp", "#!/bin/sh\necho 'No space left on device' >&2\nexit 1\n", 0o755)
	if code := s.run("hale-boot-menu", "good"); code == 0 {
		t.Error("nobody is told")
	}
	if env := s.read("boot/grub2/grubenv"); !strings.Contains(env, "boot_success=1\n") {
		t.Errorf("GRUB is told %q", env)
	}
}

func TestStartThatWasNotGood(t *testing.T) {
	s := pretend(t, menuFiles())
	s.write("restarts", "2\n", 0o644)
	s.write("boot/grub2/grub.cfg", "", 0o644)
	if code := s.run("hale-boot-menu", "good"); code != 0 || s.read("boot/grub2/grubenv") != "" {
		t.Errorf("exit %d, GRUB is told %q", code, s.read("boot/grub2/grubenv"))
	}
	// Another boot loader.
	s = pretend(t, menuFiles())
	if code := s.run("hale-boot-menu", "good"); code != 0 {
		t.Errorf("without GRUB: exit %d", code)
	}
}

func TestPrepareForTheInstaller(t *testing.T) {
	s := pretend(t, menuFiles())
	s.write("target/grub2/grub.cfg", "", 0o644)
	if code := s.run("hale-boot-menu", "prepare", s.root+"/target/grub2", "de_DE.UTF-8"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if env := s.read("target/grub2/grubenv"); env != blockSignature+"\nhale_lang=en\n" {
		t.Errorf("GRUB is told %q", env)
	}
	if s.read("target/grub2/themes/hale/look.cfg") != "new" || s.read("target/grub2/hale.cfg") != "new settings" {
		t.Error("the look or hale.cfg is missing")
	}
	for _, args := range [][]string{{"prepare"}, {"prepare", s.root + "/nowhere", "tr"}, {"good", "x"}, {"what"}, nil} {
		if code := s.run("hale-boot-menu", args...); code != 64 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}
