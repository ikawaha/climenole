#!/bin/sh
# Builds the app of climenole and installs it in /Applications, or over the
# one installed before, with the climenole command, until the app is
# distributed signed:
#
#   app/install.sh [-user] [-no-open] [ref]
#
# In a checkout, it builds the checkout. Run from curl, or given a ref (a tag
# or a branch), it clones climenole at the ref, the latest release by
# default, or main while there is none, into a temporary directory:
#
#   curl -fsSL https://raw.githubusercontent.com/ikawaha/climenole/main/app/install.sh | sh
#   curl -fsSL https://raw.githubusercontent.com/ikawaha/climenole/main/app/install.sh | sh -s -- main
#
# The app running is asked to quit first, and started again after. The
# climenole command, which the hooks of Claude Code run, is installed by go
# install, from the same source. -user installs the app in ~/Applications;
# an app installed before is replaced where it is.
set -eu

repo=https://github.com/ikawaha/climenole.git
id=io.github.ikawaha.climenole
dest=
open=yes
ref=

usage() {
	sed -n '2,18s/^# \{0,1\}//p' "$0" 2>/dev/null || echo "usage: install.sh [-user] [-no-open] [ref]"
}

while [ $# -gt 0 ]; do
	case $1 in
	-user) dest=$HOME/Applications ;;
	-no-open) open= ;;
	-h | -help | --help)
		usage
		exit 0
		;;
	-*)
		echo "install.sh: unknown flag $1" >&2
		exit 2
		;;
	*) ref=$1 ;;
	esac
	shift
done

fail() {
	echo "install.sh: $*" >&2
	exit 1
}

[ "$(uname -s)" = Darwin ] || fail "this installs the app for macOS; on Windows and Linux, see the README"
command -v go >/dev/null || fail "go is not found; install Go 1.27 or later from https://go.dev/dl/"
xcode-select -p >/dev/null 2>&1 || fail "the Xcode Command Line Tools are not installed; run: xcode-select --install"

# The checkout to build: the one of this script, or a clone.
here=$(cd "$(dirname "$0")" 2>/dev/null && pwd) || here=
if [ -z "$ref" ] && [ -n "$here" ] && [ -f "$here/build.sh" ] && grep -q "<string>$id</string>" "$here/Info.plist" 2>/dev/null; then
	src=$here
else
	command -v git >/dev/null || fail "git is not found"
	if [ -z "$ref" ]; then
		ref=$(git ls-remote --tags --refs "$repo" 'v*' | sed 's|.*refs/tags/||' | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -n 1) || ref=
		[ -n "$ref" ] || ref=main
	fi
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	echo "Cloning climenole ${ref}..."
	# Not shallow: the build counts the commits for the version of the bundle.
	git -c advice.detachedHead=false clone -q --filter=blob:none --branch "$ref" "$repo" "$tmp/climenole"
	src=$tmp/climenole/app
fi

echo "Building the app..."
"$src/build.sh" >/dev/null
app=$src/build/climenole.app

echo "Installing the climenole command..."
(cd "$src/.." && go install ./cmd/climenole)
bin=$(go env GOBIN)
[ -n "$bin" ] || bin=$(go env GOPATH | cut -d: -f1)/bin

# Where to install: where it was installed before, or else /Applications.
if [ -z "$dest" ]; then
	dest=/Applications
	if [ ! -d /Applications/climenole.app ] && [ -d "$HOME/Applications/climenole.app" ]; then
		dest=$HOME/Applications
	fi
fi
mkdir -p "$dest"
[ -w "$dest" ] || fail "$dest is not writable; install in ~/Applications with -user"
installed=$dest/climenole.app

# The app running, wherever it was started from: it holds the port.
running() { pgrep -x climenole-app >/dev/null; }
was_running=
if running; then
	was_running=yes
	echo "Quitting climenole..."
	osascript -e 'ignoring application responses' -e "tell application id \"$id\" to quit" -e 'end ignoring' >/dev/null 2>&1 || true
	i=0
	while running; do
		i=$((i + 1))
		if [ "$i" -eq 10 ]; then
			pkill -x climenole-app || true
		fi
		[ "$i" -le 20 ] || fail "climenole did not quit; quit it from its menu and run this again"
		sleep 1
	done
fi

echo "Installing ${installed}..."
staged=$dest/.climenole.app.new
rm -rf "$staged"
ditto "$app" "$staged"
rm -rf "$installed"
mv "$staged" "$installed"

if [ -n "$open" ] || [ -n "$was_running" ]; then
	open "$installed"
fi

echo "Installed: $installed ($(plutil -extract CFBundleShortVersionString raw "$installed/Contents/Info.plist") build $(plutil -extract CFBundleVersion raw "$installed/Contents/Info.plist")), and $bin/climenole"
case ":$PATH:" in
*":$bin:"*) ;;
*) echo "Add $bin to PATH: the hooks of Claude Code run climenole." ;;
esac
if ! claude mcp get climenole >/dev/null 2>&1; then
	echo "To let Claude notify you, register climenole in Claude Code:"
	echo "  $bin/climenole mcp -add"
fi
if ! grep -q 'climenole hook' "${CLAUDE_CONFIG_DIR:-$HOME/.claude}/settings.json" 2>/dev/null; then
	echo "To be told on the events of Claude Code as well, add the hooks: https://github.com/ikawaha/climenole#hooks"
fi
