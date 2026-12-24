# The boot screen and the boot menu of Hale. See README.md.
GO      ?= go
PREFIX  ?= /usr
DESTDIR ?=
usr     := $(DESTDIR)$(PREFIX)
units   := $(usr)/lib/systemd/system
MKFONT  ?= $(or $(shell command -v grub2-mkfont),$(shell command -v grub-mkfont))
MONO    ?= /usr/share/fonts/jetbrains-mono-fonts/JetBrainsMono-Regular.otf

.PHONY: build check starts fonts install clean

build:
	$(GO) build -trimpath -o build/hale-boot ./cmd/hale-boot
	build/hale-boot build build

check:
	@test -z "$$(gofmt -l cmd internal tests)" || { gofmt -l cmd internal tests; echo "run gofmt"; exit 1; }
	$(GO) vet ./...
	$(GO) test ./...

# Starts computers in an emulator (BIOS, UEFI, Secure Boot) and looks at what the boot menu does. TREE is an
# unpacked Fedora, EFI_MODULES its folder x86_64-efi from grub2-efi-x64-modules, ONLY picks tests by name.
# Pictures go to build/starts; HALE_SCREEN=1920x1080 in the environment makes them larger.
starts: build
	HALE_TREE=$(TREE) HALE_EFI_MODULES=$(EFI_MODULES) HALE_PICTURES=$(CURDIR)/build/starts \
	  $(GO) test ./tests -count=1 -timeout 30m -v -run '$(or $(ONLY),Start|Escape|Damaged|First|Titles|Medium)'

# The fonts of the boot menu, kept in the repository. MONO is JetBrains Mono.
fonts:
	$(MKFONT) -s 18 -r 0x20-0x17f,0x2010-0x2026 -o internal/menu/fonts/text.pf2 vendor/github.com/Hale-Linux/brand/typeset/fonts/Inter-Medium.ttf
	$(MKFONT) -s 16 -r 0x20-0x17f,0x2010-0x2026,0x2190-0x2193,0x2500-0x25ff -o internal/menu/fonts/mono.pf2 $(MONO)

install:
	install -d $(usr)/share/plymouth/themes/hale $(usr)/share/grub/themes/hale
	cp -r --no-preserve=ownership build/plymouth/. $(usr)/share/plymouth/themes/hale/
	cp -r --no-preserve=ownership build/grub/. $(usr)/share/grub/themes/hale/
	install -D -m 755 -t $(usr)/libexec/hale libexec/hale-splash libexec/hale-boot-menu
	install -D -m 755 -t $(usr)/lib/dracut/modules.d/96hale-splash dracut/96hale-splash/module-setup.sh
	install -D -m 644 -t $(usr)/lib/bootupd/grub2-static/configs.d grub/05_hale.cfg grub/30_uefi-firmware.cfg
	install -D -m 644 -t $(usr)/share/grub grub/hale.cfg
	install -D -m 644 -t $(units) systemd/*.service systemd/*.timer
	for u in start poweroff reboot halt kexec; do \
	  install -D -m 644 systemd/50-hale.conf $(units)/plymouth-$$u.service.d/50-hale.conf; done
	install -D -m 644 systemd/50-hale-quit.conf $(units)/plymouth-quit.service.d/50-hale.conf
	install -D -m 644 systemd/50-hale-quit-wait.conf $(units)/plymouth-quit-wait.service.d/50-hale.conf
	install -D -m 644 systemd/50-hale-finalize.conf $(units)/ostree-finalize-staged.service.d/50-hale.conf
	install -D -m 644 systemd/50-hale-getty.conf $(units)/getty@.service.d/50-hale.conf
	install -D -m 644 systemd/50-hale-getty.conf $(units)/serial-getty@.service.d/50-hale.conf
	install -d $(units)/sysinit.target.wants $(units)/graphical.target.wants $(units)/ostree-finalize-staged.service.wants
	ln -sf ../hale-splash.service ../hale-splash-first.service $(units)/sysinit.target.wants/
	ln -sf ../hale-boot-good.timer $(units)/graphical.target.wants/
	ln -sf ../hale-splash-update.service $(units)/ostree-finalize-staged.service.wants/

clean:
	rm -rf build
