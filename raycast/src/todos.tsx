// The open TODOs of climenole, by the source they came from: Enter goes back
// to the session, as a click on the notification does.
import { Action, ActionPanel, closeMainWindow, Color, Icon, List, showToast } from "@raycast/api";
import { useFetch } from "@raycast/utils";
import { ago, attempt, base, notKnown, post } from "./api";

type Notification = {
  id: number;
  at: string;
  title: string;
  message: string;
  level: string;
  todo?: string;
  source?: string;
  branch?: string;
  snoozed_until?: string;
};

const levels: Record<string, { source: Icon; tintColor: Color; tooltip: string }> = {
  attention: { source: Icon.Bell, tintColor: Color.Blue, tooltip: "Waiting for you" },
  error: { source: Icon.XMarkCircle, tintColor: Color.Red, tooltip: "Failed" },
};

export default function Command() {
  const { data, isLoading, error, revalidate } = useFetch<{ todos: Notification[] }>(`${base()}/api/todos`, {
    keepPreviousData: true,
  });
  const todos = data?.todos ?? [];
  const sources = [...new Set(todos.map((n) => n.source ?? ""))];

  if (error && !data) {
    return (
      <List>
        <List.EmptyView
          icon={Icon.ExclamationMark}
          title="climenole is not running"
          description={`Start the app of climenole, or climenole serve (${base()}).`}
          actions={
            <ActionPanel>
              <Action title="Reload" icon={Icon.ArrowClockwise} onAction={revalidate} />
            </ActionPanel>
          }
        />
      </List>
    );
  }

  return (
    <List isLoading={isLoading} searchBarPlaceholder="Search the TODOs">
      <List.EmptyView icon={Icon.CheckCircle} title="No TODOs" />
      {sources.map((source) => (
        <List.Section key={source} title={source || "No source"}>
          {todos
            .filter((n) => (n.source ?? "") === source)
            .map((n) => (
              <List.Item
                key={n.id}
                icon={levels[n.level] ?? Icon.Circle}
                title={n.todo ?? n.message}
                subtitle={n.todo ? n.message : undefined}
                keywords={[n.message, n.title, n.branch ?? ""]}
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
                            await notKnown();
                          }
                        })
                      }
                    />
                    <Action
                      title="Mark as Done"
                      icon={Icon.CheckCircle}
                      shortcut={{ modifiers: ["cmd"], key: "d" }}
                      onAction={() =>
                        attempt("Cannot mark it as done", async () => {
                          await post("/api/notifications/ack", { id: n.id });
                          await showToast({ title: "Done" });
                          revalidate();
                        })
                      }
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
                              revalidate();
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
                    <Action
                      title="Reload"
                      icon={Icon.ArrowClockwise}
                      shortcut={{ modifiers: ["cmd"], key: "r" }}
                      onAction={revalidate}
                    />
                  </ActionPanel>
                }
              />
            ))}
        </List.Section>
      ))}
    </List>
  );
}
