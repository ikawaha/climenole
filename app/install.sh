#!/bin/sh
# Builds the app of flapper and installs it in /Applications, or over the
# one installed before, with the flapper command, until the app is
# distributed signed:
#
#   app/install.sh [-user] [-no-open] [-raycast | -no-raycast] [ref]
#
# In a checkout, it builds the checkout. Run from curl, or given a ref (a tag
# or a branch), it clones flapper at the ref, the latest release by
# default, or main while there is none, into a temporary directory:
#
#   curl -fsSL https://raw.githubusercontent.com/ikawaha/flapper/main/app/install.sh | sh
#   curl -fsSL https://raw.githubusercontent.com/ikawaha/flapper/main/app/install.sh | sh -s -- main
#
# The app running is asked to quit first, and started again after. The
# flapper command, which the hooks of Claude Code run, is installed by go
# install, from the same source. -user installs the app in ~/Applications;
# an app installed before is replaced where it is.
#
# When Raycast is installed, it asks whether to import the extension of
# flapper (TODOs, Sessions) into Raycast, which needs Node.js 22 or later:
# -raycast imports it without asking, -no-raycast does not ask.
set -eu
# cd prints the directory it went to when CDPATH is set, which $(cd ...)
# would take in.
unset CDPATH

repo=https://github.com/ikawaha/flapper.git
id=io.github.ikawaha.flapper
dest=
open=yes
ref=
raycast=ask

usage() {
	sed -n '2,22s/^# \{0,1\}//p' "$0" 2>/dev/null || echo "usage: install.sh [-user] [-no-open] [-raycast | -no-raycast] [ref]"
}

while [ $# -gt 0 ]; do
	case $1 in
	-user) dest=$HOME/Applications ;;
	-no-open) open= ;;
	-raycast) raycast=yes ;;
	-no-raycast) raycast=no ;;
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
	echo "Cloning flapper ${ref}..."
	# Not shallow: the build counts the commits for the version of the bundle.
	git -c advice.detachedHead=false clone -q --filter=blob:none --branch "$ref" "$repo" "$tmp/flapper"
	src=$tmp/flapper/app
fi

echo "Building the app..."
"$src/build.sh" >/dev/null
app=$src/build/flapper.app

echo "Installing the flapper command..."
(cd "$src/.." && go install ./cmd/flapper)
bin=$(go env GOBIN)
[ -n "$bin" ] || bin=$(go env GOPATH | cut -d: -f1)/bin

# Where to install: where it was installed before, or else /Applications.
if [ -z "$dest" ]; then
	dest=/Applications
	if [ ! -d /Applications/flapper.app ] && [ -d "$HOME/Applications/flapper.app" ]; then
		dest=$HOME/Applications
	fi
fi
mkdir -p "$dest"
[ -w "$dest" ] || fail "$dest is not writable; install in ~/Applications with -user"
installed=$dest/flapper.app

# The app running, wherever it was started from: it holds the port.
running() { pgrep -x flapper-app >/dev/null; }
was_running=
if running; then
	was_running=yes
	echo "Quitting flapper..."
	osascript -e 'ignoring application responses' -e "tell application id \"$id\" to quit" -e 'end ignoring' >/dev/null 2>&1 || true
	i=0
	while running; do
		i=$((i + 1))
		if [ "$i" -eq 10 ]; then
			pkill -x flapper-app || true
		fi
		[ "$i" -le 20 ] || fail "flapper did not quit; quit it from its menu and run this again"
		sleep 1
	done
fi

echo "Installing ${installed}..."
staged=$dest/.flapper.app.new
rm -rf "$staged"
ditto "$app" "$staged"
rm -rf "$installed"
mv "$staged" "$installed"

if [ -n "$open" ] || [ -n "$was_running" ]; then
	open "$installed"
fi

# The extension of Raycast, when Raycast is installed.
raycast_installed() {
	[ -d /Applications/Raycast.app ] || [ -d "$HOME/Applications/Raycast.app" ]
}

# node22 prints the directory of a node of version 22 or later: the one in
# PATH, or one of nodebrew, nvm or Homebrew.
node22() {
	for n in "$(command -v node 2>/dev/null || true)" $(ls -d "$HOME"/.nodebrew/node/v*/bin/node "$HOME"/.nvm/versions/node/v*/bin/node /opt/homebrew/opt/node*/bin/node /usr/local/opt/node*/bin/node 2>/dev/null | sort -rV); do
		[ -x "$n" ] || continue
		major=$("$n" -p 'process.versions.node.split(".")[0]' 2>/dev/null) || continue
		if [ "$major" -ge 22 ] 2>/dev/null; then
			dirname "$n"
			return 0
		fi
	done
	return 1
}

# import_raycast imports the extension into Raycast by ray develop, stopped
# once it is imported: Raycast keeps it, built, in ~/.config/raycast.
import_raycast() {
	ext=$src/../raycast
	if [ ! -f "$ext/package.json" ]; then
		echo "This version of flapper has no extension of Raycast."
		return 0
	fi
	if ! bindir=$(node22); then
		echo "The extension of Raycast needs Node.js 22 or later; install it, and run this again with -raycast."
		return 0
	fi
	echo "Importing the extension into Raycast..."
	if ! (cd "$ext" && PATH=$bindir:$PATH npm install --no-audit --no-fund --silent >/dev/null 2>&1); then
		echo "npm install failed in $ext; the extension of Raycast is not imported." >&2
		return 0
	fi
	log=$(mktemp)
	set -m # ray develop in a process group of its own, to stop it whole
	(cd "$ext" && PATH=$bindir:$PATH exec npx ray develop -I) >"$log" 2>&1 &
	pid=$!
	set +m
	i=0
	while ! grep -q "built extension successfully" "$log" && kill -0 "$pid" 2>/dev/null && [ "$i" -lt 120 ]; do
		i=$((i + 1))
		sleep 1
	done
	sleep 2 # let Raycast take it
	kill -TERM -"$pid" 2>/dev/null || kill "$pid" 2>/dev/null || true
	wait "$pid" 2>/dev/null || true
	if grep -q "built extension successfully" "$log"; then
		echo "Imported the extension into Raycast: open TODOs or Sessions there."
	else
		echo "The extension of Raycast was not imported:" >&2
		tail -n 5 "$log" >&2
	fi
	rm -f "$log"
}

if [ "$raycast" = ask ]; then
	raycast=no
	if raycast_installed; then
		# Asked on the terminal: run from curl, the standard input is the
		# script.
		if [ -t 1 ] && (: </dev/tty) 2>/dev/null; then
			printf "Raycast is installed. Import the extension of flapper (TODOs, Sessions) into Raycast? [y/N] " >/dev/tty
			answer=
			read -r answer </dev/tty || true
			case $answer in
			[yY]*) raycast=yes ;;
			*) echo "Import it later by running this again with -raycast." ;;
			esac
		else
			echo "To import the extension of flapper into Raycast, run this again with -raycast."
		fi
	fi
fi
if [ "$raycast" = yes ]; then
	import_raycast
fi

echo "Installed: $installed ($(plutil -extract CFBundleShortVersionString raw "$installed/Contents/Info.plist") build $(plutil -extract CFBundleVersion raw "$installed/Contents/Info.plist")), and $bin/flapper"
case ":$PATH:" in
*":$bin:"*) ;;
*) echo "Add $bin to PATH: the hooks of Claude Code run flapper." ;;
esac
if ! claude mcp get flapper >/dev/null 2>&1; then
	echo "To let Claude notify you, register flapper in Claude Code:"
	echo "  $bin/flapper mcp -add"
fi
if ! grep -q 'flapper hook' "${CLAUDE_CONFIG_DIR:-$HOME/.claude}/settings.json" 2>/dev/null; then
	echo "To be told on the events of Claude Code as well, add the hooks: https://github.com/ikawaha/flapper#hooks"
fi
