package tests

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	for _, command := range []string{"good", "titles"} {
		if code := s.run("hale-boot-menu", command); code != 0 {
			t.Errorf("%s without GRUB: exit %d", command, code)
		}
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
	for _, args := range [][]string{{"prepare"}, {"prepare", s.root + "/nowhere", "tr"}, {"titles", "x"}, {"good", "x"}, {"what"}, nil} {
		if code := s.run("hale-boot-menu", args...); code != 64 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

// versions pretends that ostree keeps these versions, the first one starting by default.
func (s system) versions(made ...time.Time) {
	s.t.Helper()
	os.RemoveAll(filepath.Join(s.root, "boot/loader.0"))
	for i, m := range made {
		commit := fmt.Sprintf("%064x", m.Unix())
		s.write("sysroot/ostree/deploy/default/deploy/"+commit+".0/usr/lib/os-release", "NAME=Hale\nPRETTY_NAME=\"Hale 0.1\"\n", 0o644)
		s.write("commits/"+commit, m.UTC().Format("2006-01-02 15:04:05 +0000"), 0o644)
		link := fmt.Sprintf("sysroot/ostree/boot.0/default/kernel/%d", i)
		os.MkdirAll(filepath.Join(s.root, filepath.Dir(link)), 0o755)
		os.Remove(filepath.Join(s.root, link))
		if err := os.Symlink("../../../deploy/default/deploy/"+commit+".0", filepath.Join(s.root, link)); err != nil {
			s.t.Fatal(err)
		}
		s.write(fmt.Sprintf("boot/loader.0/entries/ostree-%d.conf", len(made)-i), entry(fmt.Sprintf("Hale 0.1 (ostree:%d)", i), i), 0o644)
	}
	os.Symlink("sysroot/ostree", filepath.Join(s.root, "ostree"))
	os.Symlink("loader.0", filepath.Join(s.root, "boot/loader"))
	s.write("bin/ostree", `#!/bin/sh
[ "$1 $2" = "--repo=$HALE_ROOT/boot/grub2/../../ostree/repo show" ] || exit 1
echo "commit $3"; echo "ContentChecksum:  abc"; echo "Date:  $(cat "$HALE_ROOT/commits/$3")"; echo; echo "    Date:  never"
`, 0o755)
}

func entry(title string, index int) string {
	return fmt.Sprintf("title %s\nversion 1\noptions root=UUID=x quiet a\\b ostree=/ostree/boot.0/default/kernel/%d rw\nlinux /ostree/default-1/vmlinuz\ninitrd /ostree/default-1/initramfs.img\n", title, index)
}

func (s system) ages(dir string) (out string) {
	for _, name := range []string{"", "/ostree-1.conf", "/ostree-2.conf", "/ostree-3.conf"} {
		if i, err := os.Stat(filepath.Join(s.root, dir+name)); err == nil {
			out += fmt.Sprintf("%s %d\n", name, i.ModTime().Unix())
		}
	}
	return out
}

func TestTitles(t *testing.T) {
	const theirs, ours = "boot/loader/entries", "boot/grub2/hale/entries"
	now := time.Now()
	this := func(month time.Month, day, hour int) time.Time {
		return time.Date(now.Year(), month, day, hour, 30, 0, 0, time.UTC)
	}
	older := time.Date(now.Year()-1, time.December, 23, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name, locale string
		made         []time.Time
		want         []string
	}{
		{"one", "tr_TR.UTF-8", []time.Time{this(5, 24, 10)}, []string{"Hale 0.1 · 24 Mayıs"}},
		{"two", "tr_TR.UTF-8", []time.Time{this(2, 24, 10), this(1, 3, 10)}, []string{"Hale 0.1 · 24 Şubat", "Önceki sürüm · 3 Ocak"}},
		{"English", "en_GB.UTF-8", []time.Time{this(12, 24, 10), this(8, 23, 10)}, []string{"Hale 0.1 · 24 December", "Previous version · 23 August"}},
		{"last year", "tr", []time.Time{this(1, 2, 10), older}, []string{"Hale 0.1 · 2 Ocak", fmt.Sprintf("Önceki sürüm · 23 Aralık %d", now.Year()-1)}},
		{"went back", "tr_TR.UTF-8", []time.Time{this(9, 1, 10), this(10, 2, 10)}, []string{"Hale 0.1 · 1 Eylül", "Daha yeni sürüm · 2 Ekim"}},
		{"three", "", []time.Time{this(12, 24, 10), this(12, 23, 10), this(12, 20, 10)}, []string{"Hale 0.1 · 24 December", "Previous version · 23 December", "Previous version · 20 December"}},
		{"in the time of the place", "tr_TR.UTF-8", []time.Time{this(12, 24, 22)}, []string{"Hale 0.1 · 25 Aralık"}},
	} {
		s := pretend(t, menuFiles())
		s.write("etc/locale.conf", "LANG="+c.locale+"\n", 0o644)
		s.write("boot/grub2/grub.cfg", "", 0o644)
		s.versions(c.made...)
		// Ages differ from file to file, and none is of today.
		for i := range c.made {
			at := now.Add(-time.Duration(i+2) * time.Hour)
			os.Chtimes(filepath.Join(s.root, theirs, fmt.Sprintf("ostree-%d.conf", i+1)), at, at)
		}
		os.Chtimes(filepath.Join(s.root, theirs), now.Add(-time.Hour), now.Add(-time.Hour))
		before := s.ages(theirs)
		if code := s.run("hale-boot-menu", "titles"); code != 0 {
			t.Errorf("%s: exit %d", c.name, code)
		}
		if s.ages(theirs) != before || s.ages(ours) != before {
			t.Errorf("%s: ages\n%swere\n%sthe entries of ostree\n%s", c.name, s.ages(ours), before, s.ages(theirs))
		}
		for i, want := range c.want {
			name := fmt.Sprintf("/ostree-%d.conf", len(c.made)-i)
			if got := s.read(ours + name); got != entry(want, i) {
				t.Errorf("%s: %s is\n%swanted title %q", c.name, name, got, want)
			}
			if got := s.read(theirs + name); got != entry(fmt.Sprintf("Hale 0.1 (ostree:%d)", i), i) {
				t.Errorf("%s: the entry of ostree became\n%s", c.name, got)
			}
		}
		first := s.stat("boot/grub2/hale")
		if s.run("hale-boot-menu", "titles"); !os.SameFile(first, s.stat("boot/grub2/hale")) {
			t.Errorf("%s: the same titles were written again", c.name)
		}
	}
}

func TestTitlesFollowOstree(t *testing.T) {
	const ours = "boot/grub2/hale/entries/"
	now := time.Now()
	day := func(d int) time.Time { return time.Date(now.Year(), 11, d, 12, 0, 0, 0, time.UTC) }
	s := pretend(t, menuFiles())
	s.write("boot/grub2/grub.cfg", "", 0o644)
	s.versions(day(12), day(11))
	s.run("hale-boot-menu", "good")
	if !strings.HasPrefix(s.read(ours+"ostree-1.conf"), "title Önceki sürüm · 11 Kasım\n") {
		t.Fatalf("a good start writes %q", s.read(ours+"ostree-1.conf"))
	}
	// An update, then the way back.
	s.versions(day(13), day(12))
	s.run("hale-boot-menu", "titles")
	if !strings.HasPrefix(s.read(ours+"ostree-2.conf"), "title Hale 0.1 · 13 Kasım\n") || !strings.HasPrefix(s.read(ours+"ostree-1.conf"), "title Önceki sürüm · 12 Kasım\n") {
		t.Errorf("after an update: %q", s.read(ours+"ostree-2.conf"))
	}
	// The same content with another age is written again, or GRUB would not take it.
	later := now.Add(time.Hour)
	os.Chtimes(s.root+"/boot/loader/entries/ostree-1.conf", later, later)
	s.run("hale-boot-menu", "titles")
	if s.ages("boot/grub2/hale/entries") != s.ages("boot/loader/entries") {
		t.Error("the ages differ")
	}
	// Another language.
	s.write("etc/locale.conf", "LANG=en_US.UTF-8\n", 0o644)
	s.run("hale-boot-menu", "good")
	if !strings.HasPrefix(s.read(ours+"ostree-1.conf"), "title Previous version · 12 November\n") {
		t.Errorf("in English: %q", s.read(ours+"ostree-1.conf"))
	}
}

// Without knowing everything, the titles of ostree are better than half of ours.
func TestTitlesThatCannotBeKnown(t *testing.T) {
	now := time.Now()
	for name, spoil := range map[string]func(system){
		"no ostree":     func(s system) { s.write("bin/ostree", "#!/bin/sh\nexit 1\n", 0o755) },
		"no deployment": func(s system) { os.Remove(s.root + "/sysroot/ostree/boot.0/default/kernel/1") },
		"no name": func(s system) {
			s.write(fmt.Sprintf("ostree/deploy/default/deploy/%064x.0/usr/lib/os-release", now.Unix()), "ID=x\n", 0o644)
		},
		"an entry of others": func(s system) { s.write("boot/loader/entries/other.conf", "title Other\nlinux /vmlinuz\n", 0o644) },
		"made in 1970":       func(s system) { s.versions(time.Unix(0, 0), time.Unix(0, 0)) },
		"no entries": func(s system) {
			os.RemoveAll(s.root + "/boot/loader.0/entries")
			os.RemoveAll(s.root + "/boot/grub2/hale")
		},
		"no entries, no link": func(s system) { os.Remove(s.root + "/boot/loader"); os.RemoveAll(s.root + "/boot/grub2/hale") },
	} {
		s := pretend(t, menuFiles())
		s.write("boot/grub2/hale/entries/ostree-1.conf", "title Older\n", 0o644)
		s.versions(now, now.Add(-24*time.Hour))
		spoil(s)
		if code := s.run("hale-boot-menu", "good"); code != 0 {
			t.Errorf("%s: exit %d", name, code)
		}
		if _, err := os.Stat(s.root + "/boot/grub2/hale"); err == nil {
			t.Errorf("%s: there are titles", name)
		}
		if env := s.read("boot/grub2/grubenv"); !strings.Contains(env, "boot_success=1\n") {
			t.Errorf("%s: GRUB is told %q", name, env)
		}
	}
}
