package main

import (
	"os"
	"strings"
)

// texts are the words of the app, in the language of the system.
type texts struct {
	serving, notServing, noNotifications, clearBanners string
	mute, muted, test, testMessage, copyMCP, atLogin   string
	quit, configError                                  string
	snooze5, snooze15, ack, open                       string
	quiet, quietMorning, quietEnd, quietNow            string
	quietSummary, minutes30, hour1, hours2             string
	todoMenu, todoTitle, todoEmpty, todoDone           string
	todoCheck, todoGo                                  string
	sessions, waiting, working, finished, failed       string
	justNow, minute, hour, keepOnTop                   string
}

func textsFor(lang string) texts {
	if lang == "ja" {
		return texts{
			serving:         "MCP: http://%s/mcp",
			notServing:      "待ち受けできません",
			noNotifications: "通知はまだありません",
			clearBanners:    "バナーをすべて閉じる",
			mute:            "ミュート（解除するまで）",
			muted:           "ミュートしています",
			test:            "試しに通知",
			testMessage:     "climenole の通知の試しです",
			copyMCP:         "claude mcp add のコマンドをコピー",
			atLogin:         "ログイン時に起動",
			quit:            "climenole を終了",
			configError:     "設定を使えません（前の設定のまま）",
			snooze5:         "5 分後",
			snooze15:        "15 分後",
			ack:             "確認した",
			open:            "クリックで、通知の来たアプリに戻る",
			todoMenu:        "TODO (%d)…",
			todoTitle:       "TODO",
			todoEmpty:       "TODO はありません",
			todoDone:        "済み",
			todoCheck:       "済みにする",
			todoGo:          "クリックで、通知の来たアプリへ",
			sessions:        "セッション",
			waiting:         "待っています",
			working:         "作業中",
			finished:        "終わりました",
			failed:          "失敗しました",
			justNow:         "たった今",
			minute:          "分",
			hour:            "時間",
			keepOnTop:       "常に手前に表示",
			quiet:           "しばらく静かに",
			quietMorning:    "朝 9 時まで",
			quietEnd:        "静かにするのをやめる",
			quietNow:        "%s まで静かにしています",
			quietSummary:    "静かにしている間に %d 件の通知がありました",
			minutes30:       "30 分",
			hour1:           "1 時間",
			hours2:          "2 時間",
		}
	}
	return texts{
		serving:         "MCP: http://%s/mcp",
		notServing:      "Cannot listen",
		noNotifications: "No notifications yet",
		clearBanners:    "Close all banners",
		mute:            "Mute (until unmuted)",
		muted:           "muted",
		test:            "Send a test",
		testMessage:     "A test of climenole",
		copyMCP:         "Copy the claude mcp add command",
		atLogin:         "Start at login",
		quit:            "Quit climenole",
		configError:     "Config not used (the one before stays)",
		snooze5:         "In 5 min",
		snooze15:        "In 15 min",
		ack:             "Seen",
		open:            "Click to go back to the app it came from",
		todoMenu:        "TODO (%d)…",
		todoTitle:       "TODO",
		todoEmpty:       "No TODOs",
		todoDone:        "Done",
		todoCheck:       "Mark as done",
		todoGo:          "Click to go to the app it came from",
		sessions:        "Sessions",
		waiting:         "Waiting for you",
		working:         "Working",
		finished:        "Finished",
		failed:          "Failed",
		justNow:         "just now",
		minute:          "min",
		hour:            "h",
		keepOnTop:       "Keep on top",
		quiet:           "Quiet for a while",
		quietMorning:    "Until 9 in the morning",
		quietEnd:        "Stop being quiet",
		quietNow:        "Quiet until %s",
		quietSummary:    "%d notifications came while it was quiet",
		minutes30:       "30 minutes",
		hour1:           "1 hour",
		hours2:          "2 hours",
	}
}

// systemLang is ja when the system prefers Japanese, else en.
func systemLang() string {
	for _, v := range []string{os.Getenv("CLIMENOLE_LANG"), os.Getenv("LC_ALL"), os.Getenv("LANG")} {
		if v != "" {
			return langOf(v)
		}
	}
	for _, l := range systemLanguages() {
		return langOf(l)
	}
	return "en"
}

func langOf(v string) string {
	if strings.HasPrefix(strings.ToLower(v), "ja") {
		return "ja"
	}
	return "en"
}
