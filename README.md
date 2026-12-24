# Hale: boot screen and boot menu

From the moment the computer is switched on until the login screen, and again when it goes off:

- **Boot screen**, a theme for Plymouth. The ring rests on its line and closes while the computer
  starts. It asks for the disk password on the line (dots, a broken ring when it was wrong, Caps Lock,
  the keyboard layout), shows updates and the first start, and opens again when the computer goes off.
- **Boot menu**, a theme for GRUB, for the installation medium and for the installed system.

Everything is drawn by one Go program from the tokens in [brand](../brand). Texts are Turkish and
English; they are pictures, because neither fonts nor languages are there so early.

    make build                  draws both themes into build/
    make check                  formatting, lint, tests
    make starts TREE=…          starts emulated computers and looks at the boot menu, see the Makefile
    make install DESTDIR=…      copies
    make fonts MONO=…           GRUB's fonts, kept in the repository (needs grub-mkfont)

## What the image needs

- `plymouth-plugin-label`. **Without it plymouthd crashes at the first picture of any theme that uses
  the script plugin**, and with it goes the question for the disk password. Fedora's script plugin
  does not depend on it. `plymouth-plugin-script` as well.
- `Theme=hale` and `DeviceScale=1` in `/usr/share/plymouth/plymouthd.defaults`; there are pictures for
  four classes of screens, so Plymouth must not enlarge them itself.
- The initramfs has to be made after these files are installed. The dracut module `96hale-splash`
  finds its way in by itself.
- Nothing has to be enabled: the units are linked to their targets.

The installer should add the kernel argument `rd.locale.LANG=` with the chosen language. It counts
before the system is there and not afterwards, so the language can still be changed later. Without
it the language is guessed from `rd.vconsole.keymap=`, and without both the first seconds have no
words and the disk password is asked for in English.

## hale-splash

Programs that work while the boot screen is shown can say so. Nothing happens when it is not there.

    hale-splash state updating      also: preparing, firmware, resetting, failed, start (back to normal)
    hale-splash progress 42         for the running state, 0 to 100
    plymouth display-message --text="Hesabın oluşturuluyor"     any other sentence, below the state

| unit                         | says                                                               |
|------------------------------|--------------------------------------------------------------------|
| `plymouth-*.service.d`       | the language and the keyboard layout                               |
| `hale-splash.service`        | the language again, now from `/etc/locale.conf`                    |
| `hale-splash-first.service`  | “Bilgisayarın hazırlanıyor” during the very first start            |
| `hale-splash-update.service` | “Sistem güncelleniyor” while ostree puts a new version in place    |

At the end `plymouth-quit.service` calls `hale-splash leave`. When `display-manager.service` is about
to start, plymouthd lets go of the screen without ending, and the last picture, a closed ring, stays
until the login screen draws. `hale-splash-keep.service` ends plymouthd 30 seconds later, a text login
at once. The installer on the medium gets the same if its unit has `Alias=display-manager.service`.

The ring stands in the middle of the screen, 121 px wide on a screen of 1080 lines (97 below 880
lines, 169 from 1330, 241 from 1700). The upper edge of the line is at 47 % of the height plus half
the ring plus one pixel. A login screen that begins with the same ring continues the picture.

## Boot menu

`/usr/share/grub/themes/hale` holds the looks. A `grub.cfg` brings one to the screen with two lines:

    set hale_look=medium
    source ($root)/boot/grub2/themes/hale/look.cfg

With Secure Boot GRUB accepts no font from the disk, so everything known beforehand is a picture. In
the look `medium` that goes for the entries too: they need `--class install`, `safe` or `firmware`.
`theme.txt` writes the titles of the entries as text and fits any menu.

On the installed system no menu is shown and nothing is drawn. Esc or F8 in the first second opens
it (on computers without UEFI Shift too; the signed GRUB for UEFI cannot see that key). It comes by
itself when there are other systems, and when nobody could use the last start: the ring is broken
then, and the older version is one key away.

`hale-boot-good.service` notes a good start. A start is good when the login screen of Hale says in the
journal that it is shown, and has not fallen since: `the login screen is shown`, from `hale-greeter`.
Where nobody is asked for a password, or the spare login screen has come, nobody sees that one; there a
person has to be at the computer for a minute, or switch it off from the desktop. A login in text does
not count. The service begins with the login screen and asks after 5 and 10 seconds, then every 10
seconds, after two minutes once a minute, and a last time when the computer is switched off. It ends as
soon as the start is noted. After 10 seconds, once everything is up, it also brings look and language in
`/boot` up to date, however the start goes on.

### What is in /boot

bootupd writes `/boot/grub2/grub.cfg` once, during the installation, and never again. `grub/05_hale.cfg`
and `grub/30_uefi-firmware.cfg` go in there, so they only hold what never has to change: they read
`/boot/grub2/hale.cfg`, and when that is missing or damaged, the computer starts without a menu.
Everything else is in `grub/hale.cfg`. It is one single statement, because GRUB runs a statement as a
whole or not at all, and after it the function that every version of the system begins with. In a menu that
function notes that a start of ours has begun: another system chosen there is no failed start of Hale.

ostree calls the versions "Hale 0.1 (ostree:0)" and "(ostree:1)". The menu shows copies of its entries
with other titles, "Hale 0.1 · 24 Aralık" and "Önceki sürüm · 23 Aralık", from `/boot/grub2/hale/entries`.
ostree remains the only one that writes to `/boot/loader/entries`. The copies count only while all of them
are as old, to the second, as its own files; otherwise its own titles are shown. The start without a
menu never uses the copies.

    hale-boot-menu prepare DIR LANGUAGE     look, hale.cfg, language and titles
    hale-boot-menu titles                   only the titles, after an update has been put in place
    hale-boot-menu good                     waits for a good start, notes it and does the same as prepare

Files that are up to date already are not written. For a system that has just been installed, run this in
the new system once ostree has written its entries: `hale-boot-menu prepare /boot/grub2 tr_TR.UTF-8`.

## Licence

GPL-3.0-or-later, see `LICENSE`.
