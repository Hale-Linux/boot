# The visual identity of Hale. See README.md.
GO      ?= go
PREFIX  ?= /usr
DESTDIR ?=
share   := $(DESTDIR)$(PREFIX)/share

.PHONY: build check generate install clean

build:
	$(GO) build -trimpath -o build/hale-brand ./cmd/hale-brand
	build/hale-brand build build

# Formatting, linting and tests. The tests also tell whether the generated files are up to date.
check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "run gofmt"; exit 1; }
	$(GO) vet ./...
	$(GO) test ./...

# Needs cjxl (libjxl) and oggenc (vorbis-tools). Everything it writes is kept in the repository.
generate:
	$(GO) run ./cmd/hale-brand generate

install:
	install -d $(share)/fonts/schibsted-grotesk $(share)/licenses/hale-brand $(share)/hale/logo $(share)/hale/sky $(share)/hale/avatars $(share)/pixmaps
	install -m 644 fonts/*.ttf $(share)/fonts/schibsted-grotesk/
	install -m 644 fonts/OFL*.txt $(share)/licenses/hale-brand/
	install -m 644 tokens.json $(share)/hale/
	install -m 644 logo/*.svg $(share)/hale/logo/
	install -m 644 build/sky/*.png $(share)/hale/sky/
	install -m 644 build/avatars/*.png build/avatars/index.json $(share)/hale/avatars/
	for s in 16 22 24 32 48 64 128 256 512; do \
	  install -D -m 644 logo/png/hale-$$s.png $(share)/icons/hicolor/$${s}x$$s/apps/hale.png; done
	install -D -m 644 logo/hale.svg $(share)/icons/hicolor/scalable/apps/hale.svg
	install -d $(share)/icons/hicolor/scalable/places
	for n in apps/start-here apps/distributor-logo apps/fedora-logo-icon apps/fedora-logo-sprite places/start-here places/distributor-logo; do \
	  ln -sf ../apps/hale.svg $(share)/icons/hicolor/scalable/$$n.svg; done
	install -m 644 logo/png/hale-128.png $(share)/pixmaps/hale.png
	install -m 644 logo/png/hale-ivory-128.png $(share)/pixmaps/system-logo-white.png
	install -d $(share)/wallpapers $(share)/icons $(share)/sounds
	cp -r --no-preserve=ownership sounds/Hale $(share)/sounds/
	cp -r --no-preserve=ownership $(wildcard wallpapers/Hale*) $(share)/wallpapers/
	cp -r --no-preserve=ownership build/icons/Hale* $(share)/icons/

clean:
	rm -rf build
