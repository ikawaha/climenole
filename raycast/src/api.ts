// The REST API of climenole, at the address of the preferences.
import { getPreferenceValues, showToast, Toast } from "@raycast/api";

export const base = () => `http://${getPreferenceValues<{ address?: string }>().address || "127.0.0.1:7320"}`;

export async function post(path: string, body?: unknown): Promise<Record<string, unknown>> {
  const res = await fetch(base() + path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body ?? {}),
  });
  if (!res.ok) {
    throw new Error(`${res.status} ${await res.text()}`);
  }
  if (res.status === 204) {
    return {};
  }
  return (await res.json()) as Record<string, unknown>;
}

// attempt runs f, and tells its failure in a toast.
export async function attempt(title: string, f: () => Promise<void>) {
  try {
    await f();
  } catch (err) {
    await showToast({ style: Toast.Style.Failure, title, message: String(err) });
  }
}

// notKnown tells that climenole does not know where the session runs, as
// after it ended; action is what the toast offers instead, such as to mark
// the TODO as done.
export const notKnown = (action?: Toast.ActionOptions) =>
  showToast({
    style: Toast.Style.Failure,
    title: "Where the session runs is not known",
    message: action
      ? "The session may have ended. The hooks of Claude Code tell where it runs."
      : "The hooks of Claude Code tell it, to the app of climenole.",
    primaryAction: action,
  });

// ago is how long ago at was, shortly.
export function ago(at: string): string {
  const minutes = Math.floor((Date.now() - new Date(at).getTime()) / 60000);
  if (minutes < 1) return "just now";
  if (minutes < 60) return `${minutes} min`;
  if (minutes < 24 * 60) return `${Math.floor(minutes / 60)} h`;
  return new Date(at).toLocaleDateString();
}
