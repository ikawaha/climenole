// The open TODOs of climenole, by the source they came from, followed by the
// sessions of Claude by their state: Enter goes back to the session, as a
// click on the notification does. A session with an open TODO is not listed
// again under the sessions.
import { Action, ActionPanel, closeMainWindow, Color, Icon, List, showToast } from "@raycast/api";
import { useFetch } from "@raycast/utils";
import { ago, attempt, base, notKnown, post } from "./api";
import { Session, states, where } from "./sessions";

type Notification = {
  id: number;
  at: string;
  title: string;
  message: string;
  level: string;
  todo?: string;
  source?: string;
  branch?: string;
  session?: string;
  snoozed_until?: string;
};

const levels: Record<string, { source: Icon; tintColor: Color; tooltip: string }> = {
  attention: { source: Icon.Bell, tintColor: Color.Blue, tooltip: "Waiting for you" },
  error: { source: Icon.XMarkCircle, tintColor: Color.Red, tooltip: "Failed" },
};

// hasTodo tells whether one of the TODOs came from the session k: from its
// source and its session, or from its source only when the TODO does not
// tell the session (Claude sent it by the tool).
function hasTodo(todos: Notification[], k: Session): boolean {
  return todos.some((n) => (n.source ?? "") === k.source && (!n.session || !k.session || n.session === k.session));
}

export default function Command() {
  const todos = useFetch<{ todos: Notification[] }>(`${base()}/api/todos`, { keepPreviousData: true });
  const sessions = useFetch<{ sessions: Session[] }>(`${base()}/api/sessions`, { keepPreviousData: true });
  const reload = () => {
    todos.revalidate();
    sessions.revalidate();
  };

  const open = todos.data?.todos ?? [];
  const sources = [...new Set(open.map((n) => n.source ?? ""))];
  const all = sessions.data?.sessions ?? [];
  const rest = all.filter((k) => !hasTodo(open, k));
  const count = new Map<string, number>();
  for (const k of all) {
    count.set(k.source, (count.get(k.source) ?? 0) + 1);
  }

  if ((todos.error && !todos.data) || (sessions.error && !sessions.data)) {
    return (
      <List>
        <List.EmptyView
          icon={Icon.ExclamationMark}
          title="climenole is not running"
          description={`Start the app of climenole, or climenole serve (${base()}).`}
          actions={
            <ActionPanel>
              <Action title="Reload" icon={Icon.ArrowClockwise} onAction={reload} />
            </ActionPanel>
          }
        />
      </List>
    );
  }

  // markDone acknowledges the TODO n: it is listed no more.
  const markDone = (n: Notification) =>
    attempt("Cannot mark it as done", async () => {
      await post("/api/notifications/ack", { id: n.id });
      await showToast({ title: "Done" });
      reload();
    });

  const reloadAction = (
    <Action title="Reload" icon={Icon.ArrowClockwise} shortcut={{ modifiers: ["cmd"], key: "r" }} onAction={reload} />
  );

  return (
    <List isLoading={todos.isLoading || sessions.isLoading} searchBarPlaceholder="Search the TODOs and the sessions">
      <List.EmptyView
        icon={Icon.CheckCircle}
        title="No TODOs or sessions"
        description="The hooks of Claude Code tell climenole of the sessions."
      />
      {sources.map((source) => (
        <List.Section key={`todo\u0000${source}`} title={`TODOs · ${source || "No source"}`}>
          {open
            .filter((n) => (n.source ?? "") === source)
            .map((n) => (
              <List.Item
                key={`todo\u0000${n.id}`}
                icon={levels[n.level] ?? Icon.Circle}
                title={n.todo ?? n.message}
                subtitle={n.todo ? n.message : undefined}
                keywords={[n.message, n.title, n.branch ?? "", source]}
                accessories={[
                  ...(n.branch ? [{ tag: n.branch }] : []),
                  ...(n.snoozed_until ? [{ icon: Icon.Clock, tooltip: `Snoozed until ${n.snoozed_until}` }] : []),
                  { text: ago(n.at), tooltip: new Date(n.at).toLocaleString() },
                ]}
                actions={
                  <ActionPanel>
                    <Action
                      title="Go Back to the Session"
                      icon={Icon.ArrowRight}
                      onAction={() =>
                        attempt("Cannot go back", async () => {
                          const res = await post(`/api/notifications/${n.id}/go-back`);
                          if (res.went) {
                            await closeMainWindow();
                          } else {
                            // As after the session ended: nowhere to go
                            // back to, and the TODO may be over.
                            await notKnown({ title: "Mark as Done", onAction: () => markDone(n) });
                          }
                        })
                      }
                    />
                    <Action
                      title="Mark as Done"
                      icon={Icon.CheckCircle}
                      shortcut={{ modifiers: ["cmd"], key: "d" }}
                      onAction={() => markDone(n)}
                    />
                    <ActionPanel.Submenu title="Snooze" icon={Icon.Clock} shortcut={{ modifiers: ["cmd"], key: "s" }}>
                      {[5, 15, 60].map((minutes) => (
                        <Action
                          key={minutes}
                          title={minutes < 60 ? `In ${minutes} Minutes` : "In 1 Hour"}
                          onAction={() =>
                            attempt("Cannot snooze it", async () => {
                              await post(`/api/notifications/${n.id}/snooze`, { minutes });
                              await showToast({ title: `Snoozed for ${minutes} min` });
                              reload();
                            })
                          }
                        />
                      ))}
                    </ActionPanel.Submenu>
                    <Action.CopyToClipboard
                      title="Copy the TODO"
                      content={n.todo ?? n.message}
                      shortcut={{ modifiers: ["cmd", "shift"], key: "c" }}
                    />
                    {reloadAction}
                  </ActionPanel>
                }
              />
            ))}
        </List.Section>
      ))}
      {(Object.keys(states) as Session["state"][]).map((state) => (
        <List.Section key={`session\u0000${state}`} title={`Sessions · ${states[state].title}`}>
          {rest
            .filter((k) => k.state === state)
            .map((k) => (
              <List.Item
                key={`session\u0000${k.source}\u0000${k.session ?? ""}`}
                icon={states[k.state].icon}
                title={k.source}
                subtitle={k.todo ?? k.message}
                keywords={[k.branch ?? "", k.todo ?? "", k.message ?? ""]}
                accessories={[
                  ...((count.get(k.source) ?? 0) > 1 && k.terminal
                    ? [{ text: where(k.terminal), tooltip: `Runs in ${k.terminal}` }]
                    : []),
                  ...(k.branch ? [{ tag: k.branch }] : []),
                  { text: ago(k.since), tooltip: `${states[k.state].title} since ${new Date(k.since).toLocaleString()}` },
                ]}
                actions={
                  <ActionPanel>
                    <Action
                      title="Go Back to the Session"
                      icon={Icon.ArrowRight}
                      onAction={() =>
                        attempt("Cannot go back", async () => {
                          const res = await post("/api/sessions/go-back", { source: k.source, session: k.session });
                          if (res.went) {
                            await closeMainWindow();
                          } else {
                            await notKnown();
                          }
                        })
                      }
                    />
                    <Action
                      title="Forget the Session"
                      icon={Icon.XMarkCircle}
                      shortcut={{ modifiers: ["cmd"], key: "d" }}
                      onAction={() =>
                        // For a session that ended without telling it (killed,
                        // or before the SessionEnd hook): it is listed no more,
                        // and its open notifications are acknowledged.
                        attempt("Cannot forget the session", async () => {
                          await post("/api/sessions/ended", { source: k.source, session: k.session });
                          await showToast({ title: "Forgotten" });
                          reload();
                        })
                      }
                    />
                    <Action.CopyToClipboard
                      title="Copy the Source"
                      content={k.source}
                      shortcut={{ modifiers: ["cmd", "shift"], key: "c" }}
                    />
                    {reloadAction}
                  </ActionPanel>
                }
              />
            ))}
        </List.Section>
      ))}
    </List>
  );
}
