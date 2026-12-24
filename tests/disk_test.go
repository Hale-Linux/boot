package tests

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

const (
	sector   = 512
	mib      = 1 << 20
	espSize  = 40 * mib
	bootSize = 112 * mib
	bootUUID = "0a1e0a1e-45aa-4bbb-8ccc-0a1e0a1e0a1e"
)

// tree is an unpacked Fedora with bootupd, GRUB for both kinds of computers, shim and a kernel. Without it
// nothing is started.
func tree(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("HALE_TREE")
	if dir == "" {
		t.Skip("HALE_TREE does not name an unpacked Fedora")
	}
	return dir
}

func one(t *testing.T, pattern string) string {
	t.Helper()
	found, _ := filepath.Glob(pattern)
	if len(found) == 0 {
		t.Fatalf("there is no %s", pattern)
	}
	return found[0]
}

func do(t *testing.T, name string, args ...string) {
	t.Helper()
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
}

// installed makes the /boot of an installed computer with two versions of the system: grub.cfg as bootupd
// writes it, the modules for both kinds of computers, and the rest by hale-boot-menu itself.
func installed(t *testing.T, language string) system {
	t.Helper()
	fedora := tree(t)
	s := pretend(t, map[string]string{"etc/locale.conf": "LANG=" + language + "\n"})
	s.write("bin/grub2-editenv", "#!/bin/sh\nexec $(command -v grub2-editenv.real || command -v grub-editenv) \"$@\"\n", 0o755)
	do(t, "mkdir", "-p", s.root+"/usr/share/grub/themes", s.root+"/boot/grub2")
	do(t, "cp", "-r", "../build/grub", s.root+"/usr/share/grub/themes/hale")
	do(t, "cp", "../grub/hale.cfg", s.root+"/usr/share/grub/")

	s.grubcfg("../grub/05_hale.cfg", "../grub/30_uefi-firmware.cfg")
	s.write("boot/grub2/bootuuid.cfg", "set BOOT_UUID=\""+bootUUID+"\"\n", 0o644)
	do(t, "cp", "-r", fedora+"/usr/lib/grub/i386-pc", s.root+"/boot/grub2/")
	efi := os.Getenv("HALE_EFI_MODULES")
	if efi == "" {
		efi = fedora + "/usr/lib/grub/x86_64-efi"
	}
	do(t, "cp", "-r", efi, s.root+"/boot/grub2/x86_64-efi")
	for _, name := range []string{"i386-pc", "x86_64-efi"} {
		if s.stat("boot/grub2/"+name+"/keystatus.mod") == nil {
			t.Fatal("both kinds of modules have to lie there")
		}
	}

	now := time.Now()
	s.versions(time.Date(now.Year(), 12, 24, 12, 0, 0, 0, time.UTC), time.Date(now.Year(), 12, 23, 12, 0, 0, 0, time.UTC))
	os.Symlink(".", s.root+"/boot/boot")
	kernel := one(t, fedora+"/usr/lib/modules/*/vmlinuz")
	for i := range 2 {
		n := 2 - i
		dir := fmt.Sprintf("/ostree/default-%d", n)
		do(t, "mkdir", "-p", s.root+"/boot"+dir)
		do(t, "cp", "--preserve=timestamps", kernel, s.root+"/boot"+dir+"/vmlinuz")
		s.write("boot"+dir+"/initramfs.img", strings.Repeat("no system in here\n", 1000), 0o644)
		s.write(fmt.Sprintf("boot/loader/entries/ostree-%d.conf", n), fmt.Sprintf("title Hale 0.1 (ostree:%d)\nversion %d\n"+
			"options root=UUID=x console=tty0 console=ttyS0 earlyprintk=serial,ttyS0 hale.version=%d ostree=/ostree/boot.0/default/kernel/%d\nlinux %s/vmlinuz\ninitrd %s/initramfs.img\n",
			i, n, n, i, dir, dir), 0o644)
	}
	if code := s.run("hale-boot-menu", "good"); code != 0 {
		t.Fatalf("hale-boot-menu good: exit %d", code)
	}
	if title := s.read("boot/grub2/hale/entries/ostree-1.conf"); !strings.Contains(title, " · 23 ") {
		t.Fatal("the versions have no names")
	}
	s.screen("boot/grub2/themes/hale/look.cfg")
	return s
}

// screen makes a look as large as HALE_SCREEN says, such as 1920x1080. By itself GRUB takes the size the
// firmware begins with, and in the emulator that is always 800x600.
func (s system) screen(look string) {
	s.t.Helper()
	if size := os.Getenv("HALE_SCREEN"); size != "" {
		s.write(look, strings.Replace(s.read(look), "gfxmode=auto", "gfxmode="+size, 1), 0o644)
	}
}

// grubcfg writes grub.cfg out of the parts of bootupd and these, as bootupd does it.
func (s system) grubcfg(ours ...string) {
	s.t.Helper()
	from := tree(s.t) + "/usr/lib/bootupd/grub2-static/"
	parts := map[string]string{}
	for _, f := range []string{"01_users.cfg", "10_blscfg.cfg", "14_menu_show_once.cfg", "41_custom.cfg"} {
		parts[f] = from + "configs.d/" + f
	}
	for _, f := range ours {
		parts[strings.TrimPrefix(filepath.Base(f), "first-")] = f
	}
	var names []string
	for name := range parts {
		names = append(names, name)
	}
	sort.Strings(names)
	b, err := os.ReadFile(from + "grub-static-pre.cfg")
	text := string(b)
	for _, name := range names {
		b, more := os.ReadFile(parts[name])
		if more != nil {
			err = more
		}
		text += "\n### BEGIN " + name + " ###\n" + string(b) + "### END " + name + " ###\n"
	}
	if err != nil {
		s.t.Fatal(err)
	}
	s.write("boot/grub2/grub.cfg", text, 0o644)
}

// disk puts /boot and the boot loaders for both kinds of computers on one disk, laid out as the installer does.
func (s system) disk() string {
	s.t.Helper()
	t, fedora := s.t, tree(s.t)
	work := t.TempDir()

	esp := filepath.Join(work, "esp")
	for _, place := range []string{"BOOT", "fedora"} {
		dir := esp + "/EFI/" + place
		do(t, "mkdir", "-p", dir)
		do(t, "cp", one(t, fedora+"/usr/lib/efi/shim/*/EFI/fedora/shimx64.efi"), one(t, fedora+"/usr/lib/efi/grub2/*/EFI/fedora/grubx64.efi"), dir)
		do(t, "cp", fedora+"/usr/lib/bootupd/grub2-static/grub-static-efi.cfg", dir+"/grub.cfg")
		do(t, "cp", s.root+"/boot/grub2/bootuuid.cfg", dir)
	}
	do(t, "cp", esp+"/EFI/BOOT/shimx64.efi", esp+"/EFI/BOOT/BOOTX64.EFI")
	do(t, "truncate", "-s", fmt.Sprint(espSize), work+"/esp.img")
	do(t, "mkfs.vfat", work+"/esp.img")
	do(t, "mcopy", "-s", "-i", work+"/esp.img", esp+"/EFI", "::/")
	do(t, "truncate", "-s", fmt.Sprint(bootSize), work+"/boot.img")
	do(t, "mkfs.ext4", "-q", "-L", "hale-boot", "-U", bootUUID, "-d", s.root+"/boot", work+"/boot.img")

	modules := fedora + "/usr/lib/grub/i386-pc"
	mkimage := "grub-mkimage"
	if _, err := exec.LookPath(mkimage); err != nil {
		mkimage = "grub2-mkimage"
	}
	do(t, mkimage, "-O", "i386-pc", "-d", modules, "-o", work+"/core.img", "-p", "(,gpt3)/grub2", "biosdisk", "ext2", "part_gpt", "mdraid1x")
	core, err := os.ReadFile(work + "/core.img")
	if err != nil {
		t.Fatal(err)
	}
	start, err := os.ReadFile(modules + "/boot.img")
	if err != nil {
		t.Fatal(err)
	}

	// The first sector starts core.img, whose first sector knows where the others are.
	head, tail := partitions([]partition{
		{"21686148-6449-6e6f-744e-656564454649", mib},
		{"c12a7328-f81f-11d2-ba4b-00a0c93ec93b", espSize},
		{"0fc63daf-8483-4772-8e79-3d69d8477de4", bootSize},
	})
	copy(head, start[:0x1b8])
	binary.LittleEndian.PutUint64(head[0x5c:], mib/sector)
	copy(head[0x66:], []byte{0x90, 0x90})
	list := core[0x1f4:]
	binary.LittleEndian.PutUint64(list, mib/sector+1)
	binary.LittleEndian.PutUint16(list[8:], uint16((len(core)+sector-1)/sector-1))
	binary.LittleEndian.PutUint16(list[10:], 0x820)
	room := make([]byte, mib)
	if copy(room, core) != len(core) {
		t.Fatal("core.img is too large")
	}
	for name, data := range map[string][]byte{"head": append(head, room...), "tail": tail} {
		if err := os.WriteFile(filepath.Join(work, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	do(t, "sh", "-c", `cd "$1" && cat head esp.img boot.img tail > disk.img && rm -r head tail esp.img boot.img core.img esp`, "sh", work)
	return filepath.Join(work, "disk.img")
}

type partition struct {
	kind string
	size uint64
}

// partitions returns the first MiB of a disk with a table of partitions that follow one another, and the last.
func partitions(all []partition) (head, tail []byte) {
	head, tail = make([]byte, mib), make([]byte, mib)
	le := binary.LittleEndian
	table, at := head[2*sector:34*sector], uint64(mib)
	for i, p := range all {
		e := table[128*i:]
		copy(e, guid(p.kind))
		copy(e[16:], guid(fmt.Sprintf("0a1e0a1e-0000-4000-8000-%012d", i+1)))
		le.PutUint64(e[32:], at/sector)
		at += p.size
		le.PutUint64(e[40:], at/sector-1)
	}
	last := (at+mib)/sector - 1
	copy(tail[mib-33*sector:], table)
	for _, h := range []struct {
		to                 []byte
		here, there, table uint64
	}{{head[sector:], 1, last, 2}, {tail[mib-sector:], last, 1, last - 32}} {
		copy(h.to, "EFI PART")
		le.PutUint32(h.to[8:], 0x10000)
		le.PutUint32(h.to[12:], 92)
		le.PutUint64(h.to[24:], h.here)
		le.PutUint64(h.to[32:], h.there)
		le.PutUint64(h.to[40:], 34)
		le.PutUint64(h.to[48:], last-33)
		copy(h.to[56:], guid("0a1e0a1e-0000-4000-8000-000000000000"))
		le.PutUint64(h.to[72:], h.table)
		le.PutUint32(h.to[80:], 128)
		le.PutUint32(h.to[84:], 128)
		le.PutUint32(h.to[88:], crc32.ChecksumIEEE(table))
		le.PutUint32(h.to[16:], crc32.ChecksumIEEE(h.to[:92]))
	}
	old := head[0x1be:] // for programs that do not know this kind of table
	old[4] = 0xee
	le.PutUint32(old[8:], 1)
	le.PutUint32(old[12:], uint32(last))
	copy(head[510:], []byte{0x55, 0xaa})
	return head, tail
}

func guid(s string) []byte {
	b, err := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	if err != nil || len(b) != 16 {
		panic(s)
	}
	for _, r := range [][2]int{{0, 3}, {1, 2}, {4, 5}, {6, 7}} {
		b[r[0]], b[r[1]] = b[r[1]], b[r[0]]
	}
	return b
}

// remembered returns what GRUB has written into grubenv on a disk.
func remembered(t *testing.T, disk string) string {
	t.Helper()
	out, err := exec.Command("debugfs", "-R", "cat /grub2/grubenv", fmt.Sprintf("%s?offset=%d", disk, 2*mib+espSize)).Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
