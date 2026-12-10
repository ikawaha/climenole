// The sessions of Claude, as climenole keeps them, and their sections in the
// list of the TODOs.
import { Color, Icon } from "@raycast/api";

export type Session = {
  source: string;
  session?: string;
  branch?: string;
  terminal?: string;
  state: "waiting" | "failed" | "stalled" | "working" | "finished";
  since: string;
  todo?: string;
  message?: string;
  updated: string;
};

// states are the sections of the sessions, in their order.
export const states: Record<Session["state"], { title: string; icon: { source: Icon; tintColor: Color } }> = {
  waiting: { title: "Waiting for You", icon: { source: Icon.Bell, tintColor: Color.Blue } },
  failed: { title: "Failed", icon: { source: Icon.XMarkCircle, tintColor: Color.Red } },
  stalled: { title: "Stalled", icon: { source: Icon.Pause, tintColor: Color.Yellow } },
  working: { title: "Working", icon: { source: Icon.CircleProgress50, tintColor: Color.Orange } },
  finished: { title: "Finished", icon: { source: Icon.CheckCircle, tintColor: Color.Green } },
};

// where tells where a session runs, to tell apart the sessions of the same
// source: the pane of Herdr, or the terminal device.
export function where(terminal: string): string {
  return terminal.replace(/^tty:\/dev\//, "");
}
