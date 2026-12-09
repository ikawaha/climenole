#!/bin/sh
# PreToolUse hook (Bash) of Claude Code: when a git command waits for
# 1Password to approve the signature (op-ssh-sign stays up), tell the user by
# climenole with a banner, a sound and a voice, and take the banner away when
# it is over. The hook returns at once; a watcher runs in the background.
input=$(cat)
cmd=$(printf '%s' "$input" | jq -r '.tool_input.command // empty' 2>/dev/null)
case $cmd in
*git*) ;;
*) exit 0 ;;
esac
source=$(basename "${PWD:-.}")
lock=${TMPDIR:-/tmp}/1password-wait
# Locks of waits that are over.
find "${TMPDIR:-/tmp}" -maxdepth 1 -name '1password-wait.*' -type d -mmin +10 -exec rmdir {} + 2>/dev/null

watch() {
	seen=0 id=
	i=0
	while [ "$i" -lt 60 ]; do
		i=$((i + 1))
		# By the name of the process: -f would also match the pgrep of
		# another watcher, whose command line has op-ssh-sign.
		if pid=$(pgrep -x op-ssh-sign | head -n 1) && [ -n "$pid" ]; then
			seen=$((seen + 1))
			# One watcher tells of a wait: the one that takes its lock.
			if [ "$seen" -eq 2 ] && [ -z "$id" ] && mkdir "$lock.$pid" 2>/dev/null; then
				body=$(jq -n --arg s "$source" '{
					level: "attention", title: "1Password",
					message: "1Password is waiting to approve the signature of git",
					todo: "Approve the signature in 1Password",
					channels: ["banner", "sound", "speech"], sound: "Ping", source: $s}')
				id=$(curl -s -m 3 -H 'Content-Type: application/json' -d "$body" \
					"http://${CLIMENOLE_ADDR:-127.0.0.1:7320}/api/notifications" | jq -r '.id // empty')
				[ -n "$id" ] || say "1Password is waiting for you"
			fi
		elif [ "$seen" -gt 0 ]; then
			break
		fi
		sleep 1
	done
	[ -n "$id" ] && curl -s -m 3 -H 'Content-Type: application/json' -d "{\"id\":$id}" \
		"http://${CLIMENOLE_ADDR:-127.0.0.1:7320}/api/notifications/ack" >/dev/null
}

watch </dev/null >/dev/null 2>&1 &
exit 0
