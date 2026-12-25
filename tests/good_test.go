package tests

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// time gives the system a clock that only sleep moves, and what journalctl and loginctl say at a time. The seconds
// count from the moment in which the login screen may come. Nothing waits for real.
func (s system) time() {
	s.write("clock", "0\n", 0o644)
	s.write("up", "0\n", 0o644) // when all units are
	s.write("journal.hale-greeter", "0 the login screen is shown\n", 0o644)
	s.write("journal.systemd-logind", "", 0o644)
	s.write("sessions", "", 0o644)
	// With a file "off" the computer is switched off at that second: systemd asks the program to end. Who waits
	// for a day waits for ever.
	s.write("bin/sleep", `#!/bin/sh
case $1 in *.*) exit ;; esac
now=$(($(cat "$HALE_ROOT/clock") + $1))
[ "$now" -lt 86400 ] || kill -KILL $PPID
if [ -e "$HALE_ROOT/off" ] && [ "$now" -ge "$(cat "$HALE_ROOT/off")" ]; then
    cp "$HALE_ROOT/off" "$HALE_ROOT/clock"
    kill -TERM $PPID
    exec /bin/sleep 5
fi
echo "$now" > "$HALE_ROOT/clock"
`, 0o755)
	s.write("bin/journalctl", `#!/bin/sh
now=$(cat "$HALE_ROOT/clock") who=
echo "$now" >> "$HALE_ROOT/questions"
for word; do case $word in --identifier=*) who=${word#*=} ;; esac; done
case " $* " in *" --boot "*" --output=cat "*) ;; *) echo "another start, another look"; exit ;; esac
while read -r at text; do [ "$at" -gt "$now" ] || echo "$text"; done < "$HALE_ROOT/journal.$who"
`, 0o755)
	// Each line: name, when it begins, when it is closing, class and service. Closing ones stay in the list.
	s.write("bin/loginctl", `#!/bin/sh
now=$(cat "$HALE_ROOT/clock") all=
while read -r name from to class service; do
    [ "$from" -le "$now" ] || continue
    all="$all $name"
    [ "$1 $2" = "show-session $name" ] || continue
    if [ "$to" -le "$now" ]; then state=closing; else state=active; fi
    printf 'Service=%s\nType=tty\nClass=%s\nState=%s\n' "$service" "$class" "$state"
done < "$HALE_ROOT/sessions"
[ "$*" != "show-seat seat0 --property=Sessions --value" ] || echo $all
`, 0o755)
}

func TestWhichStartsAreGood(t *testing.T) {
	const always = 99999
	const gone = "the login screen ended: signal: 11 (SIGSEGV) (core dumped)\n"
	for _, c := range []struct {
		name             string
		screen           string // what Hale's login screen says, after the second in which it says it
		sessions, logind string
		off              int // when the computer is switched off, 0 for never
		from, to         int // when the start is noted, never for 0
	}{
		{"the login screen comes at once", "1 the login screen is shown\n", "", "", 0, 5, 10},
		{"a computer with a slow disk", "75 the login screen is shown\n", "", "", 0, 75, 85},
		{"it is switched off five seconds after the login screen has come", "1 the login screen is shown\n", "", "", 6, 5, 6},
		{"the same on a slow one", "31 the login screen is shown\n", "", "", 36, 36, 36},
		{"switched off right away", "1 the login screen is shown\n", "", "", 2, 2, 2},
		{"a login screen that fell once and came back", "1 the login screen is shown\n4 " + gone + "7 the login screen is shown\n", "", "", 0, 10, 10},

		{"the screen stays black", "90 the login screen has no picture after 90 s\n90 the login screen cannot be shown, making way for another one\n", "", "", 300, 0, 0},
		{"the screen stays black, and nobody waits so long", "", "", "19 Power key pressed short.\n", 20, 0, 0},
		{"it falls after its first picture, again and again", "1 the login screen is shown\n1 " + gone + "2 the login screen is shown\n2 " + gone +
			"3 the login screen is shown\n3 " + gone + "3 the login screen cannot be shown, making way for another one\n", "", "", 100, 0, 0},
		{"it cannot even be started", "1 the login screen cannot be started: No such file or directory\n", "", "", 100, 0, 0},
		{"another program speaks of it", "1 somebody asks whether the login screen is shown\n", "", "", 100, 0, 0},

		{"without a password", "", fmt.Sprintf("1 1 %d user greetd\n2 1 %d manager systemd-user\n", always, always), "", 0, 60, 75},
		{"without a password, into a desktop that falls", "22 the login screen is shown\n", "1 1 20 user greetd\n", "", 0, 22, 70},
		{"without a password, black, and the button of the computer", "", fmt.Sprintf("1 1 %d user greetd\n", always), "29 Power key pressed short.\n", 30, 0, 0},
		{"without a password, and switched off from the desktop", "", "1 1 28 user greetd\n",
			"27 poweroff requested from client PID 2041 ('plasma-shutdow') (unit user@1000.service)...\n", 30, 30, 30},
		{"restarted into an update from the desktop", "", "1 1 28 user greetd\n",
			"27 reboot requested from client PID 1200 ('systemctl') (unit haled.service)...\n", 30, 30, 30},
		{"black, and the lid was closed", "", fmt.Sprintf("1 1 %d user greetd\n", always),
			"15 suspend requested from client PID 1800 ('org_kde_powerde') (unit user@1000.service)...\n29 Power key pressed short.\n", 30, 0, 0},

		{"the spare login screen, used an hour later", "3 the login screen cannot be shown, making way for another one\n",
			fmt.Sprintf("c2 5 3600 greeter plasmalogin-greeter\n4 3600 %d user plasmalogin\n", always), "", 0, 3660, 3800},
		{"the spare login screen, and nobody comes", "3 the login screen cannot be shown, making way for another one\n",
			fmt.Sprintf("c2 5 %d greeter plasmalogin-greeter\n", always), "", 7200, 0, 0},
		{"somebody who has gone is still in the list", "", "1 20 50 user plasmalogin\n", "", 400, 0, 0},
		{"two people, one after the other", "", fmt.Sprintf("1 20 50 user plasmalogin\n2 55 %d user plasmalogin\n", always), "", 0, 115, 180},
		{"only a login in text", "", fmt.Sprintf("3 40 %d user login\n", always), "", 1000, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := pretend(t, menuFiles())
			s.write("boot/grub2/grub.cfg", "", 0o644)
			s.write("journal.hale-greeter", c.screen, 0o644)
			s.write("journal.systemd-logind", c.logind, 0o644)
			s.write("sessions", c.sessions, 0o644)
			if c.off > 0 {
				s.write("off", fmt.Sprintln(c.off), 0o644)
			}
			if code := s.run("hale-boot-menu", "good"); code != 0 {
				t.Errorf("exit %d", code)
			}
			at, noted := s.noted("boot_success=1")
			if good := c.to > 0; noted != good || noted && (at < c.from || at > c.to) {
				t.Errorf("noted as good: %v, after %d s; wanted %v, between %d and %d s", noted, at, good, c.from, c.to)
			}
			if strings.Contains(s.read("boot/grub2/grubenv"), "boot_success=1\n") != noted {
				t.Errorf("GRUB is told %q", s.read("boot/grub2/grubenv"))
			}
			// The very first start is over ten seconds after the login screen may come, and the menu has its
			// files by then, however this start goes on.
			if c.off == 0 || c.off > 10 {
				at, prepared := s.noted("hale_lang=tr")
				_, started := os.Stat(s.root + "/var/lib/hale/boot/started")
				if !prepared || at != 10 || started != nil || s.read("boot/grub2/hale.cfg") != "new settings" {
					t.Errorf("the menu got its files: %v, after %d s; the first start is noted: %v", prepared, at, started == nil)
				}
			}
			// Waiting must not cost anything: hardly more than one question in a minute.
			if n, minutes := strings.Count(s.read("questions"), "\n"), s.clock()/60; n > 16+minutes {
				t.Errorf("%d questions in %d minutes", n, minutes)
			}
		})
	}
}

// The login screen is not the last that comes up, least of all on a slow computer. It counts from the moment in which
// it can be seen. The menu gets its files when the rest is up: until then others may be at work in /boot.
func TestLoginScreenBeforeTheRest(t *testing.T) {
	for up, files := range map[int]int{3: 10, 14: 20, 33: 40, 99999: 120} {
		s := pretend(t, menuFiles())
		s.write("boot/grub2/grub.cfg", "", 0o644)
		s.write("up", fmt.Sprintln(up), 0o644)
		if code := s.run("hale-boot-menu", "good"); code != 0 {
			t.Errorf("up after %d s: exit %d", up, code)
		}
		if at, good := s.noted("boot_success=1"); !good || at > 5 {
			t.Errorf("up after %d s: noted as good: %v, after %d s", up, good, at)
		}
		if at, prepared := s.noted("hale_lang=tr"); !prepared || at != files {
			t.Errorf("up after %d s: the menu got its files: %v, after %d s; wanted %d", up, prepared, at, files)
		}
	}
	unit, err := os.ReadFile("../systemd/hale-boot-good.service")
	if err != nil {
		t.Fatal(err)
	}
	// Whoever is stopped later is still there for the last question.
	if !strings.Contains(string(unit), "\nAfter=display-manager.service systemd-logind.service\n") {
		t.Error("it does not begin with the login screen")
	}
}

// noted says when GRUB was told something, in seconds.
func (s system) noted(what string) (at int, ok bool) {
	for _, line := range strings.Split(s.read("noted"), "\n") {
		if n, _ := fmt.Sscanf(line, "%d "+what, &at); n == 1 && strings.HasSuffix(line, " "+what) {
			return at, true
		}
	}
	return 0, false
}

func (s system) clock() (now int) {
	fmt.Sscan(s.read("clock"), &now)
	return now
}

// Where a person is logged in without a password, the menu gets its files before the start is known to be good.
func TestNoRoomBeforeTheStartIsGood(t *testing.T) {
	s := pretend(t, menuFiles())
	s.write("boot/grub2/grub.cfg", "", 0o644)
	s.write("journal.hale-greeter", "", 0o644)
	s.write("sessions", "1 1 99999 user greetd\n", 0o644)
	s.write("bin/cp", "#!/bin/sh\necho 'No space left on device' >&2\nexit 1\n", 0o755)
	s.write("bin/touch", "#!/bin/sh\necho 'No space left on device' >&2\nexit 1\n", 0o755)
	if code := s.run("hale-boot-menu", "good"); code == 0 {
		t.Error("nobody is told")
	}
	if _, good := s.noted("boot_success=1"); !good {
		t.Error("the start is not noted as good")
	}
	if left, _ := filepath.Glob(s.root + "/boot/grub2/themes/hale"); len(left) > 0 {
		t.Error("half of a look took the place of the old one")
	}
}

// Somebody switches the computer off in the very moment in which the start is being noted. Whoever had stayed for a minute
// may be gone when that is done, so it must not be asked again.
func TestSwitchedOffWhileItIsNoted(t *testing.T) {
	for _, program := range []string{"mountpoint", "mount", "grub2-editenv", "sync"} {
		for at, sessions := range map[int]string{5: "", 65: "1 1 99999 user greetd\n"} {
			s := pretend(t, menuFiles())
			s.write("boot/grub2/grub.cfg", "", 0o644)
			s.write("separate", "", 0o644)
			if sessions != "" {
				s.write("journal.hale-greeter", "", 0o644)
				s.write("sessions", sessions, 0o644)
			}
			s.write("bin/"+program+".real", s.read("bin/"+program), 0o755)
			s.write("bin/"+program, fmt.Sprintf(`#!/bin/sh
if [ "$(cat "$HALE_ROOT/clock")" = %d ] && [ ! -e "$HALE_ROOT/goes-off" ]; then
    : > "$HALE_ROOT/goes-off"; : > "$HALE_ROOT/sessions"
    kill -TERM $PPID
fi
exec "$0.real" "$@"
`, at), 0o755)
			code := s.run("hale-boot-menu", "good")
			if _, off := os.Stat(s.root + "/goes-off"); off != nil || code != 0 || s.clock() != at {
				t.Errorf("during %s after %d s: exit %d after %d s, switched off: %v", program, at, code, s.clock(), off == nil)
			}
			if _, good := s.noted("boot_success=1"); !good {
				t.Errorf("during %s after %d s: the start is not noted", program, at)
			}
		}
	}
}

// On a slow computer the login screen comes while the new look is still being copied, and somebody switches the computer
// off right then. The start is noted as soon as the copy is done, and systemd has to wait that long.
func TestSwitchedOffWhileTheLookIsCopied(t *testing.T) {
	s := pretend(t, menuFiles())
	s.write("boot/grub2/grub.cfg", "", 0o644)
	s.write("journal.hale-greeter", "11 the login screen is shown\n", 0o644)
	s.write("bin/cp", `#!/bin/sh
if [ "$1" = -r ] && [ ! -e "$HALE_ROOT/goes-off" ]; then
    : > "$HALE_ROOT/goes-off"; echo 12 > "$HALE_ROOT/clock"
    read -r _ _ _ waits _ < "/proc/$PPID/stat"     # who waits for the one that copies
    kill -TERM "$waits"
fi
exec /bin/cp "$@"
`, 0o755)
	if code := s.run("hale-boot-menu", "good"); code != 0 {
		t.Errorf("exit %d", code)
	}
	if at, good := s.noted("boot_success=1"); !good || at != 12 {
		t.Errorf("the start is noted: %v, after %d s", good, at)
	}
	if s.read("boot/grub2/hale.cfg") != "new settings" {
		t.Error("the menu has only some of its files")
	}
	unit, err := os.ReadFile("../systemd/hale-boot-good.service")
	if err != nil {
		t.Fatal(err)
	}
	if text := string(unit); !strings.Contains(text, "\nKillMode=mixed\n") || strings.Contains(text, "\nTimeout") {
		t.Errorf("systemd ends the copy, or does not wait for the note as long as for any other service:\n%s", text)
	}
}

// A /boot that takes no writing any more must not make every start look like the very first one.
func TestNoteThatCannotBeWritten(t *testing.T) {
	s := pretend(t, menuFiles())
	s.write("boot/grub2/grub.cfg", "", 0o644)
	s.write("separate", "", 0o644)
	s.write("bin/mount", "#!/bin/sh\necho 'cannot remount /dev/vda2 read-write' >&2\nexit 32\n", 0o755)
	if code := s.run("hale-boot-menu", "good"); code == 0 {
		t.Error("nobody is told")
	}
	if _, err := os.Stat(s.root + "/var/lib/hale/boot/started"); err != nil {
		t.Error("the first start is not noted")
	}
	if s.clock() > 10 {
		t.Errorf("it goes on for %d s", s.clock())
	}
}
