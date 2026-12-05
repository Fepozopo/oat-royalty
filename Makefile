# Build the desktop app and place distributable artifacts in dist/.
GO ?= go
DIST_DIR ?= dist
APP_PKG := ./cmd/oat-royalty
MAC_APP := $(DIST_DIR)/oat_royalty.app
# Read the same version the Go executable embeds.
VERSION := $(shell cat internal/update/VERSION)
# Keep the linker deployment target in sync with packaging/macos/Info.plist.
MACOS_MIN := 13.0

.PHONY: all darwin-arm64 windows windows-arm64 windows-amd64 package-darwin

# Build all supported architectures from an Apple silicon Mac.
all: darwin-arm64 windows

# Assemble and ad-hoc sign the Finder-launchable Gio app.
darwin-arm64:
	mkdir -p "$(MAC_APP)/Contents/MacOS"
	cp packaging/macos/Info.plist "$(MAC_APP)/Contents/Info.plist"
	plutil -insert CFBundleShortVersionString -string "$(VERSION)" "$(MAC_APP)/Contents/Info.plist"
	CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 \
		CGO_CFLAGS=-mmacosx-version-min=$(MACOS_MIN) CGO_LDFLAGS=-mmacosx-version-min=$(MACOS_MIN) \
		$(GO) build -o "$(MAC_APP)/Contents/MacOS/oat-royalty" $(APP_PKG)
	codesign --force --sign - "$(MAC_APP)"
	codesign --verify --strict "$(MAC_APP)"

# Build both Windows executables without a C compiler.
windows: windows-arm64 windows-amd64

# The GUI subsystem prevents Windows from opening a console on double-click.
windows-arm64 windows-amd64:
	mkdir -p "$(DIST_DIR)"
	CGO_ENABLED=0 GOOS=windows GOARCH=$(@:windows-%=%) \
		$(GO) build -ldflags=-H=windowsgui -o "$(DIST_DIR)/oat_royalty-$(@:windows-%=%).exe" $(APP_PKG)

# Archive the signed .app as a bundle so it can be unpacked and launched in Finder.
package-darwin: darwin-arm64
	ditto -c -k --norsrc --keepParent "$(MAC_APP)" "$(DIST_DIR)/oat_royalty-darwin-arm64.zip"
