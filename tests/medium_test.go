package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The menu of the installation medium, as the README tells to write it. HALE_MEDIUM names another grub.cfg.
const medium = `search --no-floppy --set=root -l '@LABEL@'
if [ -f ($root)/boot/grub2/themes/hale/look.cfg ]; then
    set hale_look=medium
    source ($root)/boot/grub2/themes/hale/look.cfg
fi
set default=0
set timeout=4
menuentry "Hale'yi kur  /  Install Hale" --class install --id install {
    linux ($root)/images/vmlinuz
    initrd ($root)/images/initrd.img
}
menuentry "Güvenli kipte kur  /  Install in safe mode" --class safe --id verbose {
    linux ($root)/images/vmlinuz nomodeset
    initrd ($root)/images/initrd.img
}
if [ "$grub_platform" = "efi" ]; then
    menuentry "Bilgisayarın ayarları  /  Firmware settings" --class firmware --id firmware { fwsetup }
fi
`

func TestMedium(t *testing.T) {
	fedora := tree(t)
	text := medium
	if file := os.Getenv("HALE_MEDIUM"); file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		text = string(b)
	}
	text = strings.ReplaceAll(text, "@LABEL@", "HALE")
	for i, choice := range []string{"($root)/images/vmlinuz", "($root)/images/vmlinuz"} { // to see which one starts
		at := strings.LastIndex(text, choice)
		if i == 0 {
			at = strings.Index(text, choice)
		}
		at += len(choice)
		text = text[:at] + " console=ttyS0 earlyprintk=serial,ttyS0 hale.version=" + string(rune('1'+i)) + text[at:]
	}
	const search = "search --no-floppy --set=root -l 'HALE'\nset prefix=($root)/boot/grub2\nconfigfile $prefix/grub.cfg\n"

	everywhere(t, "medium", func(t *testing.T, name string, f firmware) {
		s := pretend(t, map[string]string{"cd/boot/grub2/grub.cfg": text, "cd/EFI/BOOT/grub.cfg": search, "cd/images/initrd.img": "nothing", "embedded.cfg": search})
		cd := s.root + "/cd"
		do(t, "mkdir", cd+"/boot/grub2/themes")
		do(t, "cp", "-r", "../build/grub", cd+"/boot/grub2/themes/hale")
		s.screen("cd/boot/grub2/themes/hale/look.cfg")
		do(t, "cp", one(t, fedora+"/usr/lib/modules/*/vmlinuz"), cd+"/images/")
		var disk []string
		if f == bios {
			// The same modules as in the repository "iso"; no others are on the medium.
			modules := strings.Fields("biosdisk iso9660 part_gpt part_msdos fat normal configfile search search_label linux all_video gfxterm gfxmenu png jpeg font test echo sleep reboot halt true minicmd loadenv")
			do(t, "grub-mkimage", append([]string{"-O", "i386-pc-eltorito", "-d", fedora + "/usr/lib/grub/i386-pc", "-o", cd + "/images/eltorito.img", "-p", "/boot/grub2", "-c", s.root + "/embedded.cfg"}, modules...)...)
			do(t, "xorriso", "-as", "mkisofs", "-quiet", "-o", s.root+"/medium.iso", "-R", "-J", "-V", "HALE", "-b", "images/eltorito.img",
				"-no-emul-boot", "-boot-load-size", "4", "-boot-info-table", "--grub2-boot-info", cd)
			disk = []string{"-cdrom", s.root + "/medium.iso"}
		} else {
			do(t, "cp", one(t, fedora+"/usr/lib/efi/grub2/*/EFI/fedora/grubx64.efi"), cd+"/EFI/BOOT/")
			do(t, "cp", one(t, fedora+"/usr/lib/efi/shim/*/EFI/fedora/shimx64.efi"), cd+"/EFI/BOOT/BOOTX64.EFI")
			disk = []string{s.root + "/medium.img"}
			do(t, "truncate", "-s", "64M", disk[0])
			do(t, "mkfs.vfat", "-n", "HALE", disk[0])
			do(t, "mcopy", "-s", "-i", disk[0], cd+"/EFI", cd+"/boot", cd+"/images", "::/")
		}
		m := start(t, name, f, disk...)
		m.reaches("the menu", patience, func() bool { return m.look() == whole })
		m.tap("esc") // does nothing
		time.Sleep(time.Second)
		m.look()
		m.keep()
		m.tap("down")
		if m.look() != whole {
			t.Error("the menu does not stay")
		}
		m.name += "-down"
		m.keep()
		m.tap("ret")
		m.runs(2)
		m.saysNoErrors()
		os.Remove(filepath.Join(s.root, "medium.iso"))
	})
}
