package tests

import (
	"bufio"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Hale-Linux/brand"
)

// firmware is one kind of computer.
type firmware string

const (
	bios   firmware = "bios"
	uefi   firmware = "uefi"
	secure firmware = "secure" // UEFI with Secure Boot and the keys every computer has
)

func (f firmware) arguments(t *testing.T, work string) []string {
	t.Helper()
	if f == bios {
		// SeaBIOS writes what is on the screen to the serial line as well, as UEFI does by itself.
		if err := os.WriteFile(work+"/port", []byte{0xf8, 0x03}, 0o644); err != nil {
			t.Fatal(err)
		}
		return []string{"-machine", "pc", "-fw_cfg", "name=etc/sercon-port,file=" + work + "/port"}
	}
	code, vars := "OVMF_CODE_4M.fd", "OVMF_VARS_4M.fd"
	if f == secure {
		code, vars = "OVMF_CODE_4M.ms.fd", "OVMF_VARS_4M.ms.fd"
	}
	do(t, "cp", "/usr/share/OVMF/"+vars, work+"/vars.fd")
	return []string{"-machine", "q35,smm=on", "-global", "driver=cfi.pflash01,property=secure,value=on",
		"-drive", "if=pflash,format=raw,unit=0,readonly=on,file=/usr/share/OVMF/" + code,
		"-drive", "if=pflash,format=raw,unit=1,file=" + work + "/vars.fd"}
}

// machine is a computer that is running.
type machine struct {
	t      *testing.T
	name   string
	work   string
	conn   net.Conn
	lines  *bufio.Reader
	on     time.Time
	off    chan struct{} // closed when the computer is off
	pixels image.Image
}

var slots = make(chan struct{}, 6)

func start(t *testing.T, name string, f firmware, disk ...string) *machine {
	t.Helper()
	slots <- struct{}{}
	m := &machine{t: t, name: name, work: t.TempDir(), off: make(chan struct{})}
	args := append(f.arguments(t, m.work), "-accel", "tcg,thread=multi", "-m", "768", "-display", "none", "-no-reboot", "-nodefaults",
		"-device", "VGA,vgamem_mb=64",
		"-serial", "file:"+m.work+"/serial", "-qmp", "unix:"+m.work+"/qmp,server=on,wait=off")
	if len(disk) == 1 {
		disk = []string{"-drive", "format=raw,if=virtio,file=" + disk[0]}
	}
	p := exec.Command("qemu-system-x86_64", append(args, disk...)...)
	p.Stderr = os.Stderr
	if err := p.Start(); err != nil {
		<-slots
		t.Fatal(err)
	}
	m.on = time.Now()
	go func() { p.Wait(); close(m.off) }()
	t.Cleanup(func() { p.Process.Kill(); <-m.off; <-slots })
	for range 100 {
		if c, err := net.Dial("unix", m.work+"/qmp"); err == nil {
			m.conn, m.lines = c, bufio.NewReader(c)
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if m.conn == nil {
		t.Fatal("the emulator does not answer")
	}
	m.ask("qmp_capabilities", nil)
	return m
}

func (m *machine) send(command string, arguments any) {
	q := map[string]any{"execute": command}
	if arguments != nil {
		q["arguments"] = arguments
	}
	b, _ := json.Marshal(q)
	m.conn.Write(append(b, '\n')) // when that is not possible, there is no answer either
}

func (m *machine) ask(command string, arguments any) {
	m.t.Helper()
	m.send(command, arguments)
	for {
		line, err := m.lines.ReadBytes('\n')
		if err != nil {
			m.t.Fatalf("%s: the emulator has ended: %v. It says:\n%s", m.name, err, m.said())
		}
		var a struct {
			Return json.RawMessage
			Error  *struct{ Desc string }
		}
		if err := json.Unmarshal(line, &a); err != nil {
			m.t.Fatal(err)
		}
		if a.Error != nil {
			m.t.Fatalf("%s: %s", command, a.Error.Desc)
		}
		if a.Return != nil {
			return
		}
	}
}

func stroke(key string, down bool) any {
	return map[string]any{"events": []any{map[string]any{"type": "key",
		"data": map[string]any{"down": down, "key": map[string]any{"type": "qcode", "data": key}}}}}
}

func (m *machine) press(key string, down bool) { m.ask("input-send-event", stroke(key, down)) }

// leave presses a key that switches the computer off, and waits until it is.
func (m *machine) leave(key string) {
	m.t.Helper()
	m.send("input-send-event", stroke(key, true))
	select {
	case <-m.off:
	case <-time.After(patience):
		m.t.Fatalf("%s: the computer stays on. It says:\n%s", m.name, m.said())
	}
}

func (m *machine) tap(key string) {
	m.press(key, true)
	time.Sleep(60 * time.Millisecond)
	m.press(key, false)
	time.Sleep(200 * time.Millisecond)
}

var escapes = regexp.MustCompile(`\x1b\[[0-9;?=]*[a-zA-Z]`)

// said is what was written on the screen in letters, or by the kernel.
func (m *machine) said() string {
	b, _ := os.ReadFile(m.work + "/serial")
	return escapes.ReplaceAllString(string(b), "")
}

// started tells which version of the system runs, 0 when none does yet.
func (m *machine) started() int {
	_, line, ok := strings.Cut(m.said(), "ommand line: ")
	if _, version, found := strings.Cut(line, "hale.version="); ok && found && version != "" {
		return int(version[0] - '0')
	}
	return 0
}

type screen string

const (
	other  screen = ""       // the firmware, letters, or nothing
	whole  screen = "whole"  // our menu
	broken screen = "broken" // our menu after a start that failed
)

// look tells what is on the screen by the ring: it stands in the middle, over 36 % of the height, on the
// medium over 47 %.
func (m *machine) look() screen {
	m.t.Helper()
	file := m.work + "/screen.png"
	m.ask("screendump", map[string]any{"filename": file, "format": "png"})
	f, err := os.Open(file)
	if err != nil {
		m.t.Fatal(err)
	}
	defer f.Close()
	if m.pixels, err = png.Decode(f); err != nil {
		return other // the screen was just changing its size
	}
	night := brand.Load().Moods.Night
	b := m.pixels.Bounds()
	count := func(c brand.Color) (n int) {
		near := func(a uint32, b uint8) bool { d := int(a>>8) - int(b); return -10 < d && d < 10 }
		for y := b.Dy()*36/100 - 90; y < b.Dy()*47/100+70; y++ {
			for x := b.Dx()/2 - 70; x < b.Dx()/2+70; x++ {
				if r, g, bl, _ := m.pixels.At(x, y).RGBA(); near(r, c.R) && near(g, c.G) && near(bl, c.B) {
					n++
				}
			}
		}
		return n
	}
	if count(night.Red) > 60 {
		return broken
	}
	if count(night.Ring) > 60 {
		return whole
	}
	return other
}

// keep writes the last screen into the directory HALE_PICTURES names, for people to look at.
func (m *machine) keep() {
	m.t.Helper()
	dir := os.Getenv("HALE_PICTURES")
	if dir == "" || m.pixels == nil {
		return
	}
	b, err := os.ReadFile(m.work + "/screen.png")
	if err := errors.Join(err, os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, m.name+".png"), b, 0o644)); err != nil {
		m.t.Error(err)
	}
}

// reaches waits until something is so.
func (m *machine) reaches(what string, limit time.Duration, so func() bool) time.Duration {
	m.t.Helper()
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(150 * time.Millisecond) {
		if so() {
			return time.Since(m.on)
		}
	}
	m.look()
	m.keep()
	m.t.Fatalf("%s: %s does not happen within %v. It says:\n%s", m.name, what, limit, m.said())
	return 0
}
