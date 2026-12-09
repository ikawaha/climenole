// The sessions of Claude by their state, as the TODO window of climenole
// shows them: Enter goes back to the session.
import { Action, ActionPanel, closeMainWindow, Color, Icon, List } from "@raycast/api";
import { useFetch } from "@raycast/utils";
import { ago, attempt, base, notKnown, post } from "./api";

type Session = {
  source: string;
  branch?: string;
  state: "waiting" | "failed" | "working" | "finished";
  since: string;
  todo?: string;
  message?: string;
  updated: string;
};

const states: Record<Session["state"], { title: string; icon: { source: Icon; tintColor: Color } }> = {
  waiting: { title: "Waiting for You", icon: { source: Icon.Bell, tintColor: Color.Blue } },
  failed: { title: "Failed", icon: { source: Icon.XMarkCircle, tintColor: Color.Red } },
  working: { title: "Working", icon: { source: Icon.CircleProgress50, tintColor: Color.Orange } },
  finished: { title: "Finished", icon: { source: Icon.CheckCircle, tintColor: Color.Green } },
};

export default function Command() {
  const { data, isLoading, error, revalidate } = useFetch<{ sessions: Session[] }>(`${base()}/api/sessions`, {
    keepPreviousData: true,
  });
  const sessions = data?.sessions ?? [];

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
    <List isLoading={isLoading} searchBarPlaceholder="Search the sessions">
      <List.EmptyView
        icon={Icon.Terminal}
        title="No sessions"
        description="The hooks of Claude Code tell climenole of the sessions."
      />
      {(Object.keys(states) as Session["state"][]).map((state) => (
        <List.Section key={state} title={states[state].title}>
          {sessions
            .filter((k) => k.state === state)
            .map((k) => (
              <List.Item
                key={k.source}
                icon={states[k.state].icon}
                title={k.source}
                subtitle={k.todo ?? k.message}
                keywords={[k.branch ?? "", k.todo ?? "", k.message ?? ""]}
                accessories={[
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
                          const res = await post("/api/sessions/go-back", { source: k.source });
                          if (res.went) {
                            await closeMainWindow();
                          } else {
                            await notKnown();
                          }
                        })
                      }
                    />
                    <Action.CopyToClipboard
                      title="Copy the Source"
                      content={k.source}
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
