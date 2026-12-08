VERSION ?= $(shell cat VERSION 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null)
DIRTY := $(shell git diff --quiet HEAD -- . ':!design' 2>/dev/null || echo -dirty)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -X main.version=$(VERSION) -X main.commit=$(COMMIT)$(DIRTY) -X main.buildDate=$(BUILD_DATE)
GO ?= go
DIST ?= dist
PREFIX ?= $(HOME)/.local
PLATFORMS := "darwin arm64" "darwin amd64" "linux amd64" "linux arm64"

.PHONY: build install release checksums clean web web-check tag macos-app macos-app-test app install-app app-dev install-app-dev

# build writes ./panda for daily use, with the version, commit, and build date.
build:
	$(GO) build -trimpath -ldflags="$(LDFLAGS)" -o panda ./cmd/panda
	@./panda --version

# install builds ./panda and copies it to $(PREFIX)/bin (default ~/.local/bin).
install: build
	@mkdir -p "$(PREFIX)/bin"
	install -m 0755 panda "$(PREFIX)/bin/panda"
	@echo "installed $(PREFIX)/bin/panda"

# tag creates the annotated git tag v$(VERSION) for the current commit. It
# refuses a dirty tree and a tag that already exists.
tag:
	@git diff --quiet HEAD -- . ':!design' || { echo "tag: commit your changes first" >&2; exit 1; }
	@git rev-parse -q --verify "refs/tags/v$(VERSION)" >/dev/null && { echo "tag: v$(VERSION) exists; bump VERSION" >&2; exit 1; } || true
	git tag -a "v$(VERSION)" -m "panda $(VERSION)"
	@echo "tagged v$(VERSION)"

web:
	cd web/ui && npm ci && npm run build

web-check:
	@set -e; tmp=$$(mktemp -d); log=$$(mktemp); trap 'rm -rf "$$tmp" "$$log"' EXIT; \
	if ! (cd web/ui && npx vite build --outDir "$$tmp") >"$$log" 2>&1; then \
		cat "$$log" >&2; \
		exit 1; \
	fi; \
	if ! diff -rq "$$tmp" web/dist; then \
		echo "web-check: web/dist is stale; run make web and commit the rebuilt dashboard" >&2; \
		exit 1; \
	fi

release: web
	@mkdir -p $(DIST)
	@for target in $(PLATFORMS); do \
		set -- $$target; os=$$1; arch=$$2; \
		out="$(DIST)/panda-$$os-$$arch"; \
		echo "build $$out"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -ldflags="-s -w $(LDFLAGS)" -o "$$out" ./cmd/panda || exit 1; \
		size=$$(wc -c < "$$out" | tr -d ' '); \
		printf '%-32s %s bytes\n' "$$out" "$$size"; \
		if [ "$$size" -gt 41943040 ]; then echo "note: $$out exceeds 40 MB target"; fi; \
	done

# checksums writes dist/SHA256SUMS for the release binaries (install.sh checks it).
checksums:
	cd $(DIST) && (command -v sha256sum >/dev/null && sha256sum panda-* || shasum -a 256 panda-*) > SHA256SUMS
	@cat $(DIST)/SHA256SUMS

clean:
	rm -rf $(DIST)

# macos-app builds Panda.app into dist/Panda.app: the menu bar app (spec #41),
# its notifications (spec #42), the dashboard window, and the panda daemon
# binary at Contents/MacOS/panda (spec #52), so every macOS surface shows the
# panda icon. The menu bar app is a separate Swift package under
# apps/macos/PandaMenu built with the Xcode toolchain, so the Go build stays
# CGO-free (ADR 0013) and `make build` never needs Swift. The bundle is signed
# with CODESIGN_IDENTITY. Inside `nix develop` the Nix SDK variables are cleared
# for swift so the Xcode SDK is used.
#
#   CODESIGN_IDENTITY  the signing identity: "-" (default) is ad-hoc. A
#              keychain identity such as "Apple Development: Name (TEAMID)"
#              gives the daemon binary a stable code identity
#              (<BUNDLE_ID>.daemon), so macOS privacy grants (Documents, Music,
#              Full Disk Access) survive updates. Self-update signs a new
#              binary with the identity it finds on the installed bundle.
#
#   BUNDLE_ID  the bundle identifier (default dev.panda.menubar; a test build
#              takes another one so it never shares the installed app's
#              notification and Login Items identity)
#   PANDA_BIN   an existing panda binary to put in the bundle (for example a
#              release download); empty builds ./cmd/panda for this Mac
#   VARIANT    prod (default) or dev: dev builds "dist/Panda Dev.app" with the
#              bundle id dev.panda.menubar.dev, the name "Panda Dev", a yellow
#              icon, and PANDA_HOME ~/.panda-dev (Info.plist PandaHome), so it
#              only ever talks to the dev daemon (spec #52)
VARIANT ?= prod
ifeq ($(VARIANT),dev)
APP_FILE ?= Panda Dev
APP_NAME ?= Panda Dev
APP_HOME ?= ~/.panda-dev
BUNDLE_ID ?= dev.panda.menubar.dev
else
APP_FILE ?= Panda
APP_NAME ?= panda
APP_HOME ?=
BUNDLE_ID ?= dev.panda.menubar
endif
MACOS_PKG := apps/macos/PandaMenu
MACOS_APP := $(DIST)/$(APP_FILE).app
MACOS_SHORT_VERSION := $(shell echo '$(VERSION)' | sed 's/-.*//')
PANDA_BIN ?=
CODESIGN_IDENTITY ?= -
SWIFT ?= env -u SDKROOT -u DEVELOPER_DIR -u NIX_CFLAGS_COMPILE -u NIX_LDFLAGS -u MACOSX_DEPLOYMENT_TARGET -u CC -u CXX -u LD /usr/bin/xcrun swift

macos-app:
	@test "$$(uname -s)" = Darwin || { echo "macos-app: needs macOS" >&2; exit 1; }
	cd $(MACOS_PKG) && $(SWIFT) build -c release --product PandaMenu
	rm -rf "$(MACOS_APP)"
	mkdir -p "$(MACOS_APP)/Contents/MacOS" "$(MACOS_APP)/Contents/Resources"
	cp "$$(cd $(MACOS_PKG) && $(SWIFT) build -c release --show-bin-path)/PandaMenu" "$(MACOS_APP)/Contents/MacOS/PandaMenu"
	@if [ -n "$(PANDA_BIN)" ]; then \
		echo "bundle $(PANDA_BIN) as Contents/MacOS/panda"; \
		install -m 0755 "$(PANDA_BIN)" "$(MACOS_APP)/Contents/MacOS/panda"; \
	else \
		echo "build ./cmd/panda as Contents/MacOS/panda"; \
		CGO_ENABLED=0 $(GO) build -trimpath -ldflags="$(LDFLAGS)" -o "$(MACOS_APP)/Contents/MacOS/panda" ./cmd/panda; \
	fi
	"$(MACOS_APP)/Contents/MacOS/panda" --version
	sed -e 's/@VERSION@/$(VERSION)/' -e 's/@SHORT_VERSION@/$(MACOS_SHORT_VERSION)/' -e 's/@BUNDLE_ID@/$(BUNDLE_ID)/' \
		-e 's|@APP_NAME@|$(APP_NAME)|' -e 's|@APP_HOME@|$(APP_HOME)|' -e 's/@VARIANT@/$(VARIANT)/' \
		$(MACOS_PKG)/Info.plist.in > "$(MACOS_APP)/Contents/Info.plist"
	plutil -lint "$(MACOS_APP)/Contents/Info.plist"
	printf 'APPL????' > "$(MACOS_APP)/Contents/PkgInfo"
	@if command -v iconutil >/dev/null; then \
		mkdir -p "$(DIST)/.panda-iconset" && \
		"$(MACOS_APP)/Contents/MacOS/PandaMenu" --write-iconset "$(DIST)/.panda-iconset/AppIcon.iconset" --variant $(VARIANT) && \
		iconutil -c icns -o "$(MACOS_APP)/Contents/Resources/AppIcon.icns" "$(DIST)/.panda-iconset/AppIcon.iconset" && \
		rm -r "$(DIST)/.panda-iconset"; \
	else echo "macos-app: iconutil not found; the app has no icon"; fi
	# Sign the nested daemon binary first, then the bundle around it.
	codesign -s "$(CODESIGN_IDENTITY)" -i "$(BUNDLE_ID).daemon" --force "$(MACOS_APP)/Contents/MacOS/panda"
	codesign -s "$(CODESIGN_IDENTITY)" --force "$(MACOS_APP)"
	codesign --verify --strict "$(MACOS_APP)"
	@echo "built $(MACOS_APP) ($(VERSION), $(BUNDLE_ID), $(VARIANT))"

# app is the short name of macos-app.
app: macos-app

# app-dev builds the development app "dist/Panda Dev.app" (VARIANT=dev).
app-dev:
	$(MAKE) macos-app VARIANT=dev

# install-app-dev installs "dist/Panda Dev.app" into ~/Applications. It
# registers it with LaunchServices but leaves the panda CLI, every launchd
# agent, and the production app alone, and does not open it.
install-app-dev:
	apps/macos/install-app.sh --yes --app "$(DIST)/Panda Dev.app" --app-dir "$(HOME)/Applications" --no-cli-link --no-launchd --no-open

# install-app installs dist/Panda.app into /Applications and points the panda CLI
# and the launchd agent at the binary inside it (spec #52). It does not restart
# a running daemon; the script prints how. APP_DIR changes the folder.
APP_DIR ?= /Applications
install-app:
	apps/macos/install-app.sh --yes --app "$(MACOS_APP)" --app-dir "$(APP_DIR)"

# macos-app-test runs the Swift unit tests of the menu bar app.
macos-app-test:
	cd $(MACOS_PKG) && $(SWIFT) test

# --- panda-ramen ---------------------------------------------------------
# The binary is named panda (panda.exe on Windows); the package stays ./cmd/panda
# so upstream merges stay clean. The upstream targets above are unchanged.
PANDA_PLATFORMS := "linux amd64" "linux arm64" "darwin amd64" "darwin arm64" "windows amd64" "windows arm64"
PANDA_EXE := $(if $(filter windows,$(shell $(GO) env GOOS)),.exe,)

.PHONY: panda panda-release

# panda writes ./panda (./panda.exe on Windows) for this machine.
panda:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="$(LDFLAGS)" -o panda$(PANDA_EXE) ./cmd/panda
	@./panda$(PANDA_EXE) --version

# panda-release cross-builds dist/panda-<os>-<arch> (.exe for Windows) with CGO off.
panda-release:
	@mkdir -p $(DIST)
	@for target in $(PANDA_PLATFORMS); do \
		set -- $$target; os=$$1; arch=$$2; ext=; [ "$$os" = windows ] && ext=.exe; \
		out="$(DIST)/panda-$$os-$$arch$$ext"; \
		echo "build $$out"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -ldflags="-s -w $(LDFLAGS)" -o "$$out" ./cmd/panda || exit 1; \
	done
