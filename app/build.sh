#!/bin/sh
# Builds build/flapper.app: the app of flapper on Wails, for macOS.
# Signed ad hoc, for this Mac only. The app serves the MCP tools itself;
# register it with `flapper mcp -add` or the item of its menu.
set -eu
# cd prints the directory it went to when CDPATH is set, which $(cd ...)
# would take in.
unset CDPATH

cd "$(dirname "$0")"
app="build/flapper.app"

# The oldest macOS the app runs on: that of the Go runtime (Go 1.27 runs on
# macOS 13). It is also LSMinimumSystemVersion in Info.plist; change both
# together.
macos=13.0
export MACOSX_DEPLOYMENT_TARGET="$macos"
export CGO_CFLAGS="-O2 -g -mmacosx-version-min=$macos"
test "$(plutil -extract LSMinimumSystemVersion raw Info.plist)" = "$macos" # Info.plist differs

rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp Info.plist "$app/Contents/"
# private_mac_apis lets the webviews of the banner and the flash draw no
# background (WKWebView has no public API for it): without it, the flash
# covers the screen in white.
go build -tags private_mac_apis -ldflags "-extldflags '-mmacosx-version-min=$macos -Wl,-no_warn_duplicate_libraries'" -o "$app/Contents/MacOS/flapper-app" .

# The icon of the app, from icon.png (1024 pixels square): the engraving of
# the flapper. Up to 64 pixels, where the engraving is lost, icon-small.png
# is used instead: the balloon of the menu bar.
if [ -f icon.png ]; then
	icons=$(mktemp -d)
	trap 'rm -rf "$icons"' EXIT
	mkdir "$icons/icon.iconset"
	for size in 16 32 128 256 512; do
		for scale in 1 2; do
			px=$((size * scale))
			src=icon.png
			if [ "$px" -le 64 ] && [ -f icon-small.png ]; then
				src=icon-small.png
			fi
			name="icon_${size}x${size}"
			[ "$scale" = 2 ] && name="${name}@2x"
			sips -s format png -Z "$px" "$src" --out "$icons/icon.iconset/$name.png" >/dev/null
		done
	done
	iconutil -c icns -o "$app/Contents/Resources/icon.icns" "$icons/icon.iconset"
fi

plutil -replace CFBundleVersion -string "$(git rev-list --count HEAD 2>/dev/null || echo 0)" "$app/Contents/Info.plist"

codesign --force --sign - "$app"
echo "$app"
