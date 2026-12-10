package design

import (
	. "goa.design/goa-ai/dsl"
	. "goa.design/goa/v3/dsl"

	"github.com/ikawaha/goaaiplugins/mcpinstructions"
)

// RequiredAttribute defines an attribute and marks it as required.
func RequiredAttribute(name string, args ...any) {
	Attribute(name, args...)
	Required(name)
}

const (
	levelDesc    = "How much it asks of the user, which chooses how it is told when channels is left out: info (a notification), success (a notification and a sound), warning (a banner and a sound), error and attention (a banner, a sound and a flash of the screen). attention is for when Claude waits for the user: a question, a permission, a choice"
	channelsDesc = "How to tell it, instead of the ones of the level: notification (the notification center of macOS), banner (a banner at the top right of the screen that stays until clicked for error and attention), flash (the edges of the screen glow for a moment), sound (a sound of the system), speech (the message read aloud). Leave it out to let the user's settings decide"
	soundDesc    = "A sound of the system to play instead of the one of the level: Basso, Blow, Bottle, Frog, Funk, Glass, Hero, Morse, Ping, Pop, Purr, Sosumi, Submarine or Tink"
	sourceDesc   = "What the notification is about, shown with the title: the name of the directory of the project (the last element of the working directory), so that the user knows which session it came from. When the user answers in that session, the hooks of Claude Code acknowledge the open notifications of the same source"
)

const todoDesc = "What you want the user to do, as a short imperative sentence the user can check off, in the language of the conversation, such as \"Approve the migration plan\" or \"Choose the name of the package\". Give it with level attention and error: it heads the item in the TODO list of the user, and message below it tells what happened. Leave it out when nothing is asked of the user"

// todoDSL is the form of todo.
var todoDSL = func() {
	MinLength(1)
	MaxLength(200)
	Example("Approve the migration plan")
}

const branchDesc = "Leave it out: the hooks of Claude Code set it. The git branch the session works on, shown with source; when left out, the one the hooks told last for the same source"

// branchDSL is the form of branch.
var branchDSL = func() {
	MaxLength(200)
	Example("feat/todo")
}

const terminalDesc = "Leave it out: the hooks of Claude Code set it. Where the session runs in its terminal app, to go back to it when the user clicks the notification: herdr:<terminal> for Herdr, or tty:<device> for Terminal and iTerm2; when left out, the one the hooks told last for the same source"

// terminalDSL is the form of terminal.
var terminalDSL = func() {
	Pattern(`^(herdr:[A-Za-z0-9_-]{1,64}|tty:/dev/tty[A-Za-z0-9]{1,16})$`)
	Example("herdr:t1k")
}

const sessionDesc = "Leave it out: the hooks of Claude Code set it. The ID of the session of Claude Code it came from, which tells apart the sessions that run in the same directory; when left out, the session of the same source that was told of last"

// sessionDSL is the form of session.
var sessionDSL = func() {
	Pattern(`^[A-Za-z0-9_-]{1,64}$`)
	Example("9f1c2d3e-4b5a-6c7d-8e9f-0a1b2c3d4e5f")
}

const appDesc = "Leave it out: the hooks of Claude Code set it. The bundle identifier of the app the session runs in (such as com.apple.Terminal), brought to the front when the user clicks the notification; when left out, the one the hooks told last for the same source"

// appDSL is the form of a bundle identifier.
var appDSL = func() {
	Pattern(`^[A-Za-z0-9][A-Za-z0-9.-]*$`)
	MaxLength(255)
	Example("com.apple.Terminal")
}

const repeatDesc = "Only when you cannot go on without the decision of the user and it is urgent (such as a production operation that waits for an approval): tell it again every every_minutes until the user acknowledges it (or answers in the session), for for_minutes at most. The second time adds a flash of the screen, the third a voice. At most 3 notifications repeat at a time. Leave it out otherwise"

var levelDSL = func() {
	Enum("info", "success", "warning", "error", "attention")
}

var channelDSL = func() {
	Enum("notification", "banner", "flash", "sound", "speech")
}

var soundDSL = func() {
	Enum("Basso", "Blow", "Bottle", "Frog", "Funk", "Glass", "Hero", "Morse", "Ping", "Pop", "Purr", "Sosumi", "Submarine", "Tink")
}

// NotificationType is a notification that was sent.
var NotificationType = Type("Notification", func() {
	Description("A notification sent to the user")
	RequiredAttribute("id", Int64, "ID of the notification")
	RequiredAttribute("at", String, "When it was sent", func() {
		Format(FormatDateTime)
		Example("2026-12-08T15:00:00+09:00")
	})
	RequiredAttribute("title", String, "Title", func() { Example("Build finished") })
	RequiredAttribute("message", String, "Message", func() { Example("All 128 tests passed.") })
	Attribute("todo", String, "What Claude wants the user to do, when it said", todoDSL)
	RequiredAttribute("level", String, levelDesc, levelDSL)
	Attribute("source", String, sourceDesc, func() { Example("climenole") })
	Attribute("app", String, "The bundle identifier of the app brought to the front when the user clicks the notification", appDSL)
	Attribute("branch", String, "The git branch of the session it came from", branchDSL)
	Attribute("terminal", String, "Where the session runs in its terminal app, to go back to it on a click", terminalDSL)
	Attribute("session", String, "The ID of the session of Claude Code it came from, when the hooks told it", sessionDSL)
	RequiredAttribute("channels", ArrayOf(String, channelDSL), "How it was told; empty when the user muted the notifications, none of the channels worked, or it told nothing new of its session (from the hooks, after Claude told the same in the same turn), or it is a success that ended a turn shorter than hooks.quiet_turn_seconds of the config; it is then acknowledged")
	RequiredAttribute("muted", Boolean, "The user muted the notifications, or made them quiet for a while (quiet_until): it was kept in the history but not told")
	Attribute("quiet_until", String, "Until when the user made the notifications quiet, when it was not told for that; the open ones are summed up when it is over", func() {
		Format(FormatDateTime)
	})
	RequiredAttribute("status", String, "open until the user (or Claude, or a hook when the user answered in the session) acknowledges it", func() {
		Enum("open", "acknowledged")
	})
	Attribute("acknowledged_at", String, "When it was acknowledged; left out while it is open", func() {
		Format(FormatDateTime)
	})
	Attribute("snoozed_until", String, "When it is told again, after the user snoozed it; left out when it is not snoozed", func() {
		Format(FormatDateTime)
	})
	RequiredAttribute("reminded", Int, "How many times it was told again, after a snooze or by repeat")
	Attribute("repeat_until", String, "Until when it is told again, every every_minutes of repeat, while it is open; left out when it does not repeat, or no longer", func() {
		Format(FormatDateTime)
	})
})

// Quiet is whether the notifications are told now.
var Quiet = Type("Quiet", func() {
	Description("Whether the notifications are told now")
	RequiredAttribute("muted", Boolean, "The user muted the notifications until unmuted")
	Attribute("quiet_until", String, "Until when the notifications are quiet; left out when they are not", func() {
		Format(FormatDateTime)
	})
})

// SessionType is the state of a session of Claude, as its notifications
// and the hooks tell.
var SessionType = Type("Session", func() {
	Description("The state of a session of Claude, as its notifications and the hooks tell")
	RequiredAttribute("source", String, "The source of the session: the name of its working directory", func() {
		Example("climenole")
	})
	Attribute("session", String, "The ID of the session of Claude Code, which tells apart the sessions of the same source; left out when the hooks did not tell it", sessionDSL)
	Attribute("branch", String, "The git branch of the session", func() {
		Example("feat/todo")
	})
	Attribute("terminal", String, "Where the session runs in its terminal app: herdr:<terminal> or tty:<device>", terminalDSL)
	RequiredAttribute("state", String, "waiting (Claude waits for the user), failed (a task failed), stalled (Claude works, but no tool runs and nothing moved for hooks.stall_minutes), working (the user answered, and Claude works) or finished (Claude finished its turn)", func() {
		Enum("waiting", "failed", "stalled", "working", "finished")
	})
	RequiredAttribute("since", String, "When it came to its state", func() {
		Format(FormatDateTime)
	})
	Attribute("todo", String, "What it waits for, or what to do about its failure: the todo of the notification that told it")
	Attribute("message", String, "The message of the notification that told it waits or failed")
	RequiredAttribute("updated", String, "The last time the session was told of", func() {
		Format(FormatDateTime)
	})
})

// Repeat is how a notification is told again until it is acknowledged.
var Repeat = Type("Repeat", func() {
	Description("Tell the notification again every every_minutes, until it is acknowledged or for_minutes are over")
	RequiredAttribute("every_minutes", Int, "Minutes between the times it is told", func() {
		Minimum(1)
		Maximum(60)
		Example(10)
	})
	RequiredAttribute("for_minutes", Int, "Minutes after which it is no longer told again; at least every_minutes", func() {
		Minimum(1)
		Maximum(120)
		Example(60)
	})
})

var NotificationList = Type("NotificationList", func() {
	Description("Notifications sent, the newest first")
	RequiredAttribute("notifications", ArrayOf(NotificationType))
})

const mcpInstructions = `climenole is the flapper of the user: it taps the user on the shoulder on this Mac, with a notification, a banner, a flash of the screen, a sound or a voice, so that the user can do other things while you work.
Call notify when the user would want to come back to this session: a long task (a build, tests, a migration, a long investigation) is finished or failed, or you wait for the user (a question, a choice, a permission, a review). Use level attention when you wait for the user, error when a task failed, success when it is done, and info for the rest.
Do not notify for each step, nor when the user is clearly watching the conversation and answers at once: one notification at the end of a task, or when you start to wait, is enough. Keep the message short (one sentence that tells what happened), and give source (the name of the directory of the project) so that the user knows which session it came from.
With level attention and error, the notification goes into the TODO list of the user until it is acknowledged: give todo, what you want the user to do, as a short imperative sentence the user can check off (such as "Approve the migration plan" or "Look at the 2 failing tests in auth"), in the language of the conversation. The message tells what happened; the todo tells what to do about it.
Use repeat only when you cannot go on without the decision of the user and it is urgent; never for a finished task.
When you no longer wait for what a notification asked (the user answered in another way, or the task went on without it), acknowledge it with acknowledge_notification and its id, so that it is not told again. When the user answers in the session, the hooks of Claude Code acknowledge it.`

var _ = Service("notify", func() {
	Description("Notifications from Claude to the user of this Mac.")

	MCP("climenole", "0.1.0", func() {
		mcpinstructions.Instructions(mcpInstructions)
	})
	JSONRPC(func() { POST("/mcp") })

	Method("send", func() {
		Description("Tell the user something: a notification, a banner, a flash, a sound or a voice, as the level and the settings of the user say.")
		Payload(func() {
			RequiredAttribute("message", String, "What happened, in one or two short sentences", func() {
				MinLength(1)
				MaxLength(1000)
				Example("The tests passed. Ready to commit?")
			})
			Attribute("title", String, "Title; by default the one of the level (Done, Failed, Waiting for you, ...)", func() {
				MaxLength(200)
				Example("Tests finished")
			})
			Attribute("level", String, levelDesc, func() {
				levelDSL()
				Default("info")
			})
			Attribute("source", String, sourceDesc, func() {
				MaxLength(100)
				Example("climenole")
			})
			Attribute("channels", ArrayOf(String, channelDSL), channelsDesc)
			Attribute("sound", String, soundDesc, soundDSL)
			Attribute("repeat", Repeat, repeatDesc)
			Attribute("app", String, appDesc, appDSL)
			Attribute("branch", String, branchDesc, branchDSL)
			Attribute("terminal", String, terminalDesc, terminalDSL)
			Attribute("session", String, sessionDesc, sessionDSL)
			Attribute("todo", String, todoDesc, todoDSL)
		})
		Result(NotificationType)
		Error("bad_request", ErrorResult, "repeat is not valid: for_minutes shorter than every_minutes, or too many notifications repeat already")
		HTTP(func() {
			POST("/api/notifications")
			Response("bad_request", StatusBadRequest)
		})
		Tool("notify", "Tap the user on the shoulder: tell the user that a long task finished or failed, or that you wait for an answer, with a notification, a banner, a flash of the screen, a sound or a voice. Use it once at the end of a task or when you start to wait, not for each step", func() {
			ReadOnlyHint(false)
			DestructiveHint(false)
			IdempotentHint(false)
			OpenWorldHint(false)
		})
	})

	Method("ack", func() {
		Description("Acknowledge notifications: the one of id, or all the open ones of source (with session, the ones of that session and the ones whose session is not known). An acknowledged notification is not told again, and its banner goes.")
		Payload(func() {
			Attribute("id", Int64, "ID of the notification to acknowledge")
			Attribute("source", String, "Acknowledge all the open notifications of this source", func() {
				MinLength(1)
				MaxLength(100)
			})
			Attribute("app", String, "Leave it out: the hooks of Claude Code set it, with source, when the user answers in the session. The bundle identifier of the app the session runs in, kept for the session", appDSL)
			Attribute("branch", String, "Leave it out: the hooks of Claude Code set it, with source. The git branch the session works on, kept for the session", branchDSL)
			Attribute("terminal", String, "Leave it out: the hooks of Claude Code set it, with source. Where the session runs in its terminal app (herdr:<terminal>, tty:<device>), kept for the session", terminalDSL)
			Attribute("session", String, "Leave it out: the hooks of Claude Code set it, with source. The ID of the session of Claude Code the user answered in: only its notifications, and the ones whose session is not known, are acknowledged", sessionDSL)
			Attribute("tool_ended", Boolean, "Leave it out: the hooks of Claude Code set it, with source. A tool of the session ended (PostToolUse), which tool_started told began")
		})
		Result(func() {
			RequiredAttribute("acknowledged", ArrayOf(Int64), "IDs of the notifications acknowledged now; empty when there were none open")
		})
		Error("not_found", ErrorResult, "No notification has the id")
		Error("bad_request", ErrorResult, "Neither id nor source is given, or both are, or app, branch, terminal, session or tool_ended is given with id")
		HTTP(func() {
			POST("/api/notifications/ack")
			Response("not_found", StatusNotFound)
			Response("bad_request", StatusBadRequest)
		})
		Tool("acknowledge_notification", "Acknowledge a notification you sent with notify (by its id) when you no longer wait for what it asked, such as when the user answered in another way or the task went on without it, so that it is not told again and its banner goes", func() {
			ReadOnlyHint(false)
			DestructiveHint(false)
			IdempotentHint(true)
			OpenWorldHint(false)
		})
	})

	// snooze is for the user (the banners, the CLI), not a tool: Claude does
	// not decide when the user is told again.
	Method("snooze", func() {
		Description("Tell a notification again after minutes, as the user asked.")
		Payload(func() {
			RequiredAttribute("id", Int64, "ID of the notification")
			RequiredAttribute("minutes", Int, "Tell it again after this many minutes", func() {
				Minimum(1)
				Maximum(1440)
			})
		})
		Result(NotificationType)
		Error("not_found", ErrorResult, "No notification has the id")
		HTTP(func() {
			POST("/api/notifications/{id}/snooze")
			Response("not_found", StatusNotFound)
		})
	})

	// set_quiet and get_quiet are for the user (the menu, the CLI), not
	// tools: Claude does not make the user deaf to it.
	Method("set_quiet", func() {
		Description("Make the notifications quiet for minutes: they are kept but not told, the repeats and the snoozes too; when it is over, the ones still open are summed up in one. 0 ends it now.")
		Payload(func() {
			RequiredAttribute("minutes", Int, "How long, in minutes; 0 to end it now", func() {
				Minimum(0)
				Maximum(2880)
			})
		})
		Result(Quiet)
		HTTP(func() {
			POST("/api/quiet")
		})
	})

	Method("get_quiet", func() {
		Description("Tell whether the notifications are muted or quiet now.")
		Result(Quiet)
		HTTP(func() {
			GET("/api/quiet")
		})
	})

	// list_todos, go_back, list_sessions and go_back_to_session are for the
	// user (launchers such as Raycast), and tool_started and session_ended
	// for the hooks, not tools.
	Method("list_todos", func() {
		Description("List the TODOs of the user that are open: the notifications of error and attention not acknowledged, the oldest first.")
		Result(func() {
			RequiredAttribute("todos", ArrayOf(NotificationType), "The open TODOs, the oldest first")
		})
		HTTP(func() {
			GET("/api/todos")
		})
	})

	Method("go_back", func() {
		Description("Go back to the session a notification came from, as a click on it does: bring its app to the front, and its terminal (the pane of Herdr, the tab of Terminal or iTerm2). It does not acknowledge the notification.")
		Payload(func() {
			RequiredAttribute("id", Int64, "ID of the notification")
		})
		Result(func() {
			RequiredAttribute("went", Boolean, "Whether it went back; false when the app of the session is not known, or climenole runs without the app")
		})
		Error("not_found", ErrorResult, "No notification has the id")
		HTTP(func() {
			POST("/api/notifications/{id}/go-back")
			Response("not_found", StatusNotFound)
		})
	})

	Method("list_sessions", func() {
		Description("List the sessions of Claude told of in the last 12 hours, by their state: the waiting ones first, the one that waits the longest first; then the failed, the stalled, the working and the finished ones, the latest first.")
		Result(func() {
			RequiredAttribute("sessions", ArrayOf(SessionType), "The sessions")
		})
		HTTP(func() {
			GET("/api/sessions")
		})
	})

	Method("tool_started", func() {
		Description("Tell that a tool of a session of Claude starts (the PreToolUse hook), so that a session is not taken to have stalled while its tools run, such as a long build. It acknowledges nothing.")
		Payload(func() {
			RequiredAttribute("source", String, "The source of the session", func() {
				MinLength(1)
				MaxLength(100)
			})
			Attribute("session", String, "The ID of the session of Claude Code; when left out, the session of the source told of last", sessionDSL)
		})
		HTTP(func() {
			POST("/api/sessions/tool-started")
			Response(StatusNoContent)
		})
	})

	Method("session_ended", func() {
		Description("Tell that a session of Claude ended (the SessionEnd hook, or the user, of a session that ended without it): its open notifications are acknowledged, and the ones whose session is not known when no other session of the source is left, and the session is listed no more.")
		Payload(func() {
			RequiredAttribute("source", String, "The source of the session", func() {
				MinLength(1)
				MaxLength(100)
			})
			Attribute("session", String, "The ID of the session of Claude Code, as list_sessions gives it; left out for a session whose ID is not known", sessionDSL)
		})
		HTTP(func() {
			POST("/api/sessions/ended")
			Response(StatusNoContent)
		})
	})

	Method("go_back_to_session", func() {
		Description("Go back to a session of Claude, as a click on one of its notifications does: bring its app to the front, and its terminal.")
		Payload(func() {
			RequiredAttribute("source", String, "The source of the session", func() {
				MinLength(1)
				MaxLength(100)
			})
			Attribute("session", String, "The ID of the session of Claude Code, as list_sessions gives it; when left out, the session of the source told of last", sessionDSL)
		})
		Result(func() {
			RequiredAttribute("went", Boolean, "Whether it went back; false when the app of the session is not known, or climenole runs without the app")
		})
		Error("not_found", ErrorResult, "No session has the source (and the session)")
		HTTP(func() {
			POST("/api/sessions/go-back")
			Response("not_found", StatusNotFound)
		})
	})

	Method("list", func() {
		Description("List the notifications sent, the newest first.")
		Payload(func() {
			Attribute("limit", Int, "Maximum number of notifications", func() {
				Minimum(1)
				Maximum(200)
				Default(20)
			})
		})
		Result(NotificationList)
		HTTP(func() {
			GET("/api/notifications")
			Param("limit")
		})
		Tool("list_notifications", "List the notifications sent to the user, the newest first, with how each was told (or that the user muted them)", func() {
			ReadOnlyHint(true)
			OpenWorldHint(false)
		})
	})
})
