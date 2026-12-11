<p align="center">
  <img src="assets/logo/icon.png" width="128" height="128" alt="climenole: from Grandville's engraving of a flapper of Laputa, the flapper with his bladder on a stick, and his master with the bladder at his ear">
</p>

<h1 align="center">climenole</h1>

<blockquote>
  <p>It seems the minds of these people are so taken up with intense speculations, that they neither can speak, nor attend to the discourses of others, without being roused by some external taction upon the organs of speech and hearing; for which reason, those persons who are able to afford it always keep a <strong>flapper</strong> (the original is <em>climenole</em>) in their family, as one of their domestics; nor ever walk abroad, or make visits, without him.</p>
  <p align="right">— Jonathan Swift, <em>Gulliver's Travels</em>, Part III, Chapter II</p>
</blockquote>

<p align="center">
  <strong>Your flapper for Claude: a tap on the shoulder while you are lost in other work.<br>When a task is done, when it failed, when Claude starts waiting for you.</strong>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/go-%E2%89%A51.27-00ADD8" alt="Go ≥ 1.27">
  <img src="https://img.shields.io/badge/platform-macOS%2013%2B-lightgrey?logo=apple" alt="macOS 13+">
  <img src="https://img.shields.io/badge/MCP-notify-3478f6" alt="MCP: notify">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-AGPL--3.0-blue.svg" alt="License: AGPL-3.0"></a>
  <a href="https://goa.design"><img src="assets/badges/built-with-goa.svg" alt="Built with Goa"></a>
  <a href="https://goa.design/docs/2-goa-ai/"><img src="assets/badges/built-with-goa-ai.svg" alt="Built with Goa-AI"></a>
</p>

<p align="center">
  English | <a href="README.ja.md">日本語</a>
</p>

---

climenole is a menu bar app that brings the news of Claude Code to your Mac. Claude only calls the MCP tool `notify`; climenole decides, by how much it asks of you, whether to tell it with the notification center, a banner at the top right, a glow on the edges of the screen, a sound, or a voice.

<p align="center">
  <img src="assets/images/hero.svg" width="820" alt="When Claude starts waiting for permission to git push, the edges of the screen glow blue, a Waiting for you banner appears at the top right, and the Ping sound plays">
</p>

## Why climenole

You hand Claude a long task and move to another window. Then you miss that it finished, or that it has been stopped for minutes asking for a permission. The bell of a terminal is not heard when its window is hidden.

- **Claude tells you itself** — the MCP instructions ask for one notification at the end of a long task, on a failure, or when Claude starts to wait for you. Claude writes the message, so you see at a glance what happened and what is wanted
- **The weight decides the way** — a finished task is a notification and a sound; a permission to give is a banner that stays until clicked, and a glow of the screen. `source` (the project) tells which session it came from
- **It never takes your keys** — banners and the glow are panels that do not take the focus: what you type stays where it was, and clicks go through the glow. They show above full-screen apps and on every Space
- **Hooks, to be sure** — call `climenole hook` from the `Notification` and `Stop` hooks of Claude Code, and you are told even when Claude forgets the tool. The same news twice within 3 seconds is told once

```mermaid
flowchart LR
  C["🤖 Claude Code"] -->|"MCP: notify"| S
  H["🪝 hooks · ⌨️ CLI"] -->|"REST"| S
  subgraph A["🎈 climenole (menu bar)"]
    S["127.0.0.1:7320"] --> L{"level"}
  end
  L --> N["🔔 notification center"]
  L --> B["🪧 banner"]
  L --> F["✨ screen glow"]
  L --> P["🔊 sound · 🗣️ voice"]
```

## How it tells you

| level | when | how | sound |
|---|---|---|---|
| ⬜ `info` | anything else | notification | — |
| 🟩 `success` | a task is done | notification · sound | Glass |
| 🟨 `warning` | worth a look | banner · sound | Funk |
| 🟥 `error` | a task failed | sticky banner · sound · glow | Basso |
| 🟦 `attention` | waiting for an answer or a permission | sticky banner · sound · glow | Ping |

A click on a banner acknowledges it; its buttons "In 5 min" and "In 15 min" snooze it, to be told again then. The banner of a notification acknowledged elsewhere (by a hook, by Claude) goes.

**Told again until acknowledged**: when Claude cannot go on without your decision and it is urgent (such as a production operation that waits for your approval), it sends with `repeat`. The notification is told again every interval until it is acknowledged or the time is over; the second time adds the glow of the screen, the third a voice. The interval is 1 to 60 minutes, the time at most 120 minutes, and at most 3 notifications repeat at a time.

```json
{ "message": "Waiting for your approval of the production migration", "level": "attention", "repeat": { "every_minutes": 10, "for_minutes": 60 } }
```

**Quiet for a while**: in a meeting, make the notifications quiet with "Quiet for a while" in the menu (30 minutes, 1 hour, 2 hours, until 9 in the morning) or `climenole quiet 1h`. Meanwhile, the notifications are kept in the history and nothing is told, repeats and snoozes neither; when it is over, the ones still open are summed up in one ("N notifications came while it was quiet"). It goes on after a restart of the app, with a `z` beside the balloon in the menu bar. Claude learns from `muted` and `quiet_until` in the result of notify that you were not told. "Mute" stops them until you unmute.

Pass `channels` (`notification`, `banner`, `flash`, `sound`, `speech`) and `sound` to choose otherwise for one notification; change the defaults of the levels in the [configuration](#configuration). When the notification center does not allow climenole, notifications are shown as banners. On macOS, `speech` reads in the voice of the system, or, for a text in another language than the system (English on a Mac in Japanese), in a voice of that language (Samantha, Kyoko).

## Configuration

Change how each level is told in `~/.config/climenole/config.yaml` (`$XDG_CONFIG_HOME/climenole/config.yaml`, or where `CLIMENOLE_CONFIG` says). What you leave out is the default. The app and `climenole serve` take a change without a restart.

```yaml
levels:
  success:
    channels: [sound]                          # a sound only when a task is done
  attention:
    channels: [banner, sound, flash, speech]   # read it aloud too when Claude waits
    sound: Hero
  info:
    channels: []                               # keep info in the history only

banner:
  seconds: 15                                  # how long a banner that is not sticky stays (8 by default)
  screen: primary                              # the screen with the menu bar (mouse by default: the one with the pointer)
```

With several displays, the edges of every screen glow, and banners appear on the screen with the mouse pointer.

```sh
climenole config -init   # write an example
climenole config         # check the config and print how each level is told
```

A config with a mistake (a field it does not know, a channel or a sound that does not exist) is not used: the one before stays, and the app tells why in its menu, `climenole serve` in its log.

### TODO

The notifications of `error` and `attention`, for which you have something to do, are your TODOs until you acknowledge them. **TODO (N)…** in the menu opens a window of them: check one off when it is done, or click it to go back to the app it came from. The menu bar shows how many are open next to the balloon. They are kept in `~/.local/state/climenole/todos.json` across restarts; done ones stay below for 3 days.

📌 at the top right keeps the window on top of the other apps.

The MCP instructions ask Claude to give `todo` with them: what it wants you to do, as a short sentence you can check off ("Approve the migration plan"). It heads the item, and the banner, with `message` (what happened) below it. Notifications from the hooks have none, and show the message.

**From Raycast**: the command **TODOs and Sessions** of the extension in [`raycast/`](raycast) lists the open TODOs by source, then the sessions of Claude by their state. On a TODO, Enter goes back to the session, as a click on the notification does; ⌘D marks it as done, ⌘S snoozes it. The sessions come after, a session with an open TODO only by its TODO: the ones waiting for you (the one that has waited the longest first), the failed, the stalled, the working and the finished ones, with what a waiting one waits for and for how long, and where each runs when two run in the same directory; Enter goes back to one, and ⌘D forgets one that ended without telling it (killed, or before the `SessionEnd` hook), with its open TODOs. The states come from the hooks, so add the [hooks](#hooks); a session told of nothing for 12 hours goes. It is not in the Raycast Store. The [install script](#getting-started) imports it when Raycast is installed: it asks, or imports it at once with `-raycast` (on another Mac too: `curl … | sh -s -- -raycast`). It needs Node.js 22 or later; the script finds it in `PATH`, nodebrew, nvm or Homebrew. Raycast keeps the extension built, so the checkout may go. By hand, in a checkout:

```sh
cd raycast && npm install && npm run dev   # imports it into Raycast; stop it with Ctrl-C, and the command stays
```

To update it, run the install script again with `-raycast` (or `git pull` and the commands above).

It uses `GET /api/todos`, `POST /api/notifications/{id}/go-back`, `GET /api/sessions` and `POST /api/sessions/go-back` of the REST API. Going back needs the app of climenole (not `climenole serve`), and where the session runs, which the hooks tell.

### Forward to your phone while you are away

climenole sends nothing outside the Mac by itself. Give it a command, and it runs the command on the notifications of `error` and `attention` while the Mac has not been used for 5 minutes, so that the command sends them on: to [ntfy](https://ntfy.sh), Pushover, a webhook of Slack, anything with a command line.

```yaml
forward:
  command: curl -fsS -H "Title: $CLIMENOLE_TITLE" -d "$CLIMENOLE_MESSAGE" https://ntfy.sh/<a long random topic>
  levels: [error, attention]   # the default
  away_minutes: 5              # 0 to forward always
```

- The notification is in `CLIMENOLE_ID`, `CLIMENOLE_LEVEL`, `CLIMENOLE_TITLE`, `CLIMENOLE_MESSAGE`, `CLIMENOLE_TODO`, `CLIMENOLE_SOURCE` and `CLIMENOLE_AT`. Quote them (`"$CLIMENOLE_MESSAGE"`); the text is never pasted into the command
- The command runs by `/bin/sh -c` (on Windows, by PowerShell: use `$env:CLIMENOLE_MESSAGE`) in your home directory, one at a time, for a minute at most; a level whose `channels` are `[]` is forwarded all the same. Nothing is forwarded while muted or quiet
- What Claude wrote leaves your Mac: send the title alone if the messages may hold what should not. A topic of ntfy.sh is read by anyone who knows its name, so make it long and random. When the command holds a secret, `chmod 600` the config; `climenole config` warns when others may read it

## Getting started

**1. Install the app**

The app is not distributed yet: an install script builds it from the source, installs it in `/Applications` with the `climenole` command, and opens it. Running it again updates both. It needs Go 1.27 or later, git, and the Xcode Command Line Tools.

```sh
curl -fsSL https://raw.githubusercontent.com/ikawaha/climenole/main/app/install.sh | sh
```

Or, in a clone, read the script and run `./app/install.sh` there. `-user` installs the app in `~/Applications`; `-raycast` also imports the [extension of Raycast](#todo) without asking (when Raycast is installed, the script asks; `-no-raycast` does not); a ref (`sh -s -- main`) chooses what to build, the latest release by default, or `main` while there is none.

The flapper appears in the menu bar and serves MCP on `127.0.0.1:7320`. Its menu has the latest news, mute, a test notification, a copy of the registration command, and start at login. To use the notification center, allow climenole in System Settings › Notifications.

**2. Register it with Claude Code**

```sh
climenole mcp -add
# = claude mcp add --transport http --scope user climenole http://127.0.0.1:7320/mcp
```

**3. Try it**

```sh
climenole send -level attention -source myproj "Ready for your review"
```

Now give Claude a long task, and go do something else.

### Windows and Linux

Without the app, `climenole serve` serves the same MCP tools and API on Windows and Linux too, and tells with what the system has. There are no banners nor glows: those levels are told as notifications.

| | Notification | Sound | Voice |
|---|---|---|---|
| macOS | notification center (osascript) | afplay | say |
| Linux | `notify-send` (urgent for error and attention) | `canberra-gtk-play`, or `paplay` (the freedesktop sound theme) | `spd-say`, or `espeak-ng` |
| Windows | a toast | PowerShell (`C:\Windows\Media`) | PowerShell (System.Speech) |

The names of the sounds stay those of macOS (`Glass`, `Ping`, ...); each system plays one of its own near it. `forward.away_minutes` knows the idle time only on macOS: elsewhere, the notifications are forwarded always.

Running Claude Code in WSL and climenole on Windows, WSL reaches `127.0.0.1` of Windows only with the mirrored networking (`networkingMode=mirrored` in `.wslconfig`).

### The app on Windows and Linux

The app builds on Windows and Linux too, but has been tried on macOS only: what follows is what it should do.

```sh
cd app
go build -ldflags "-H windowsgui" -o climenole-app.exe .   # Windows: needs the WebView2 runtime (in Windows 11)
go build -o climenole-app .                                # Linux: needs GTK 4 and WebKitGTK 6.0 (libgtk-4-dev, libwebkitgtk-6.0-dev)
```

- The balloon is blue in the tray, as there are no template icons; the count of TODOs is in its tooltip
- Windows: banners go to the screen with the mouse pointer, and are kept out of the taskbar
- Linux: banners go to the primary screen. On Wayland, where an app cannot place its windows nor keep them above the others, banners and glows are told as notifications. GNOME shows the tray only with the AppIndicator extension
- Clicking a notification does not bring an app to the front (the hooks tell the app on macOS only)

## Hooks

To be told on the events of Claude Code as well, add hooks to `~/.claude/settings.json`:

```json
{
  "hooks": {
    "Notification": [{ "hooks": [{ "type": "command", "command": "climenole hook" }] }],
    "Stop": [{ "hooks": [{ "type": "command", "command": "climenole hook" }] }],
    "UserPromptSubmit": [{ "hooks": [{ "type": "command", "command": "climenole hook" }] }],
    "PreToolUse": [{ "hooks": [{ "type": "command", "command": "climenole hook" }] }],
    "PostToolUse": [{ "hooks": [{ "type": "command", "command": "climenole hook" }] }],
    "SessionEnd": [{ "hooks": [{ "type": "command", "command": "climenole hook" }] }]
  }
}
```

| event | level | message |
|---|---|---|
| `Notification` (waiting for a permission or input) | `attention` | the message of Claude Code |
| `Stop` (Claude finished its answer) | `success` | Claude finished |
| `SubagentStop` | `info` | A subagent finished |
| `UserPromptSubmit` (you answered) | — | acknowledges the open notifications of the session, and tells where it runs |
| `PostToolUse` (a tool ran, as after you gave a permission) | — | the same |
| `PreToolUse` (a tool starts) | — | tells that the tool runs, so that the session is not taken to have stalled meanwhile |
| `SessionEnd` (the session ended: `/exit`, `/clear`, the terminal closed) | — | acknowledges the open notifications of the session, and lists it no more |

With both the MCP tool and the hooks, a turn is told once: when Claude told that it finished, waits or failed, the `Stop` hook at the end of the turn is kept in the history but not told, and while a session waits, the reminder of the `Notification` hook ("Claude is waiting for your input") is not told again nor made a TODO of its own. A permission asked is told, as only the hook can tell it. The hooks are there for when Claude forgets the tool, and for what it cannot tell.

A turn that ends within 30 seconds of your answer is not told to have finished either: you are likely still looking. Its `success` is kept in the history, and the session shows as finished; attention, errors and permissions are told all the same. It needs `UserPromptSubmit` (or `PostToolUse`, for a permission allowed) to tell when the turn began; without them every turn is told. Change the 30 seconds in the [configuration](#configuration), 0 to tell every turn:

```yaml
hooks:
  quiet_turn_seconds: 30
```

A session in which Claude works but nothing has moved for 5 minutes (no tool runs, no notification, no answer) is told to have stalled, once, as a `warning` ("Claude has not moved for 5 minutes"): Claude may have stopped on an error of the API, or hung. It shows as stalled in Raycast until something moves again. It needs `PreToolUse`, to tell a long build from a stall: a session without it is never taken to have stalled. Change the 5 minutes in the [configuration](#configuration), 0 never to tell it:

```yaml
hooks:
  stall_minutes: 5
```

A session is told by its `source` (the name of the directory it started in, `CLAUDE_PROJECT_DIR`, so that a `cd` of Claude does not make it another session), and by the ID of the session of Claude Code, which the hooks tell: two sessions in the same directory are two sessions, and an answer in one of them takes away only its own notifications. What Claude sends by the tool has no ID: it goes to the session of its source told of last, and an answer in any session of the source takes it away. A new session in the same terminal (`/clear`) ends the one before. With `UserPromptSubmit` and `PostToolUse`, a banner does not stay after you answered, and a snoozed notification does not come back. Giving a permission does not run `UserPromptSubmit`, so `PostToolUse` is needed to take away the notification of a permission (it runs `climenole hook` once for each tool). With `SessionEnd`, the TODOs of a session that ended do not stay with nobody to answer them; those Claude sent by the tool go too when no other session of the source is left. A session killed does not run `SessionEnd`: mark its TODOs as done by hand (⌘D in Raycast, or from the toast when it cannot go back).

The hooks also tell the git branch of the session, shown with the source ("climenole · feat/todo") on banners, notifications and the TODO list, with a color for each source; the TODO list groups its items by source. They tell which app the session runs in (the terminal, from `__CFBundleIdentifier`), and climenole keeps it for the source: click a banner, or a notification in the notification center, and that app comes to the front, also for the notifications Claude sends by the tool: in Herdr, Terminal and iTerm2, the very terminal or tab of the session (the hooks tell `HC_TERMINAL_ID` of Herdr, or the terminal device of Claude Code). Terminal and iTerm2 ask once to let climenole control them. `UserPromptSubmit` and `PostToolUse` tell them too, so after a restart of the app the session is known again as soon as you answer, or a tool runs. The × of a banner only closes it.

`climenole hook` never fails (exit code 0), even when climenole is not running, so it never stops Claude. `-level`, `-message` and `-channel` override the event.

### When 1Password waits to sign a commit

When git signs commits with 1Password (`gpg.ssh.program` is `op-ssh-sign`), a commit Claude makes waits for you to approve it in 1Password, often without your noticing. [`examples/1password-wait.sh`](examples/1password-wait.sh) is a `PreToolUse` hook that tells you: when a command of Claude runs git, it watches in the background, and when `op-ssh-sign` waits for 2 seconds, it sends an `attention` with a banner, a sound and a voice ("Approve the signature in 1Password"), and acknowledges it when the signature is over. One notification for each wait; nothing when 1Password signs at once. It needs `jq`.

```sh
mkdir -p ~/.claude/hooks
curl -fsSL https://raw.githubusercontent.com/ikawaha/climenole/main/examples/1password-wait.sh -o ~/.claude/hooks/1password-wait.sh
```

```json
"PreToolUse": [
  { "matcher": "Bash", "hooks": [{ "type": "command", "command": "sh \"$HOME/.claude/hooks/1password-wait.sh\"", "timeout": 5 }] }
]
```

## CLI

```sh
climenole serve                         # serve without the app, also on Windows and Linux
climenole send [-level L] [-title T] [-source S] [-channel C,...] [-sound NAME] MESSAGE
climenole hook                          # tell the event of a hook, read from stdin: send, or acknowledge
climenole send -repeat-every 10 -repeat-for 60 -level attention MESSAGE   # every 10 minutes until acknowledged
climenole ack ID | -source S            # acknowledge a notification (-source: all the open ones of a session)
climenole snooze ID MINUTES             # tell a notification again after minutes
climenole quiet [1h30m | 90 | off]      # be quiet for a while, or stop (no argument: tell whether it is)
climenole mcp [-add] [-scope user]      # the command that registers climenole with Claude Code
climenole config [-init]                # check the config (-init writes an example)
```

`CLIMENOLE_ADDR` changes the address (loopback only).

## Under the hood

As ebira and acron, the API is written in the Goa DSL and the MCP tools are generated by goa-ai: REST and MCP go through the same endpoints.

```
design/            Goa + goa-ai design (the notify service, MCP tools notify · list_notifications)
gen/               generated code (do not edit)
internal/service   history, defaults of the levels, mute, deduplication
internal/server    REST (/api/notifications) and MCP (/mcp)
internal/config    where the config (~/.config/climenole/config.yaml) and the state (~/.local/state/climenole/state.json) are; the config, read and watched
internal/present   osascript · afplay · say (without the app)
cmd/climenole      CLI
app/               Wails v3 menu bar app (banners, glow, notification center)
```

- **This Mac only** — it listens on the loopback, and refuses requests for another Host (DNS rebinding) and requests with an Origin (web pages)
- **Nothing leaves** — the history is kept in the memory of the app, the latest 200

## Development

```sh
go run goa.design/goa/v3/cmd/goa gen github.com/ikawaha/climenole/design
go test ./...
(cd app && go vet -tags private_mac_apis .)
```

The app is built with the `private_mac_apis` tag, so that the webviews of the banners and the glow draw no background (`app/build.sh` gives it). `CLIMENOLE_DEBUG=1` turns on the debug log of Wails.

## Credits

- Logo and the icon of the app: from an engraving by J.-J. Grandville (1803–1847), *Voyages de Gulliver dans des contrées lointaines*, vol. 2, Furne et Cie, Paris, 1838, p. 17, cropped from the scan at the [Internet Archive](https://archive.org/details/voyagesdegullive02swif), with the paper and the show-through cleaned. Public domain
- Quotations: Jonathan Swift, *Gulliver's Travels* (1726), from [Project Gutenberg](https://www.gutenberg.org/ebooks/829)

## License

[AGPL-3.0-only](LICENSE) (not any later version)
