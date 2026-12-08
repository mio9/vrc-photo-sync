#!/bin/sh
# Re-generate the Windows icon resources from the app artwork.
#
#   ./set-icon.sh [icon]        default: photosync.png   (.png square, 256x256+
#                                                         recommended, or .ico)
#
# The app has TWO icons and they come from different places:
#
#   1. Window titlebar + taskbar while running — main.go compiles photosync.png
#      in with //go:embed and hands it to gui.WindowCfg.IconPNG. Replacing
#      photosync.png and rebuilding is enough; nothing here is required.
#   2. Explorer, desktop shortcuts, pinned taskbar — read from the exe's
#      Windows resources. go build embeds rsrc_windows_*.syso automatically,
#      and go-winres generates those files. THIS script does #2.
#
# So: point this script at any square PNG and it becomes both icons (it copies
# it over photosync.png). Rerun it after changing the artwork, then commit
# photosync.png AND the generated rsrc_windows_*.syso files, then ./build.sh.
#
# Windows caches icons per path, so after rebuilding you may still see the old
# icon in Explorer: rename the exe, or run  ie4uinit.exe -show , or restart
# Explorer.
set -e
cd "$(dirname "$0")"

ICON=${1:-photosync.png}
[ -f "$ICON" ] || { echo "set-icon: no such icon file: $ICON" >&2; exit 1; }
case "$ICON" in
	*.png | *.ico) ;;
	*) echo "set-icon: want a square .png (256x256+) or .ico, got: $ICON" >&2; exit 1 ;;
esac

# One source of truth: the embedded window icon reads photosync.png.
if [ "$ICON" != "photosync.png" ]; then
	cp "$ICON" photosync.png
	echo "set-icon: installed $ICON as photosync.png (embedded window icon)"
fi

PATH="$PATH:$(go env GOPATH)/bin"
command -v go-winres >/dev/null 2>&1 || go install github.com/tc-hib/go-winres@latest

# Same version rule as build.sh: the release tag if HEAD has one, else unset.
VERSION=$(git describe --tags --match 'v[0-9]*' --exact-match 2>/dev/null || true)
VERSION=${VERSION#v}
if [ -n "$VERSION" ]; then
	VERSION_ARGS="--file-version=$VERSION --product-version=$VERSION"
else
	VERSION_ARGS=""
fi

# --manifest none: go-gui sets DPI awareness at runtime itself, so no Windows
# manifest is wanted here (and none belongs in the console build).
# shellcheck disable=SC2086
go-winres simply \
	--icon photosync.png \
	--manifest none \
	--product-name "VRC Photo Sync" \
	--file-description "VRChat photo sync for Immich and Google Photos" \
	--copyright "MIT License (c) 2026 Mio Nekoya" \
	$VERSION_ARGS

echo "set-icon: wrote rsrc_windows_*.syso from photosync.png — commit them and run ./build.sh"
