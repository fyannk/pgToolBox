import { useEffect, useId, useRef, useState } from "react";
import { ApiError } from "../api/fetcher";
import { getClusterSummary } from "../api/generated/endpoints/clusters/clusters";
import { m } from "../paraglide/messages.js";

type State =
  | { kind: "idle" }
  | { kind: "loading" }
  | { kind: "copied" }
  | { kind: "manual"; text: string }
  | { kind: "failed"; error: unknown };

/**
 * CopySummary — "Copy as Markdown" on a Cluster's overview: the verdict, each
 * finding with its source and age, the sources that are not live, the console
 * page and the time, rendered by the console (GET .../summary) so the words are
 * the screen's and every value from the cluster is escaped there. The summary is
 * read on the click, never ahead of it. Where the browser has ClipboardItem the
 * write is started inside the click with the summary still being read (Safari
 * refuses a write that comes after an await); otherwise, or when that write is
 * refused, writeText is tried with the text. When the clipboard is refused (an
 * insecure origin, a denied permission, a browser that wants the copy inside
 * the click) the text is shown selected so it can be copied by hand.
 */
/** The clipboard write, begun now with the text to come: a refused write or a failed read both reject. */
function writeWhileReading(reading: Promise<string>): Promise<void> {
  const blob = reading.then((t) => new Blob([t], { type: "text/plain" }));
  // The read's failure is handled by the caller; this copy of it must not surface as unhandled.
  blob.catch(() => {});
  return navigator.clipboard.write([new ClipboardItem({ "text/plain": blob })]);
}

export function CopySummary({
  namespace,
  cluster,
  load = getClusterSummary,
}: {
  namespace: string;
  cluster: string;
  /** Reads the summary; the generated client by default, a stand-in in tests. */
  load?: (namespace: string, cluster: string) => Promise<string>;
}) {
  const [state, setState] = useState<State>({ kind: "idle" });
  const area = useRef<HTMLTextAreaElement>(null);
  const flavourId = useId();
  useEffect(() => {
    if (state.kind === "manual") area.current?.select();
    if (state.kind !== "copied") return;
    const id = setTimeout(() => setState({ kind: "idle" }), 4_000);
    return () => clearTimeout(id);
  }, [state]);

  // Synchronous up to the clipboard write: nothing is awaited before it, so the click's activation still holds.
  const copy = () => {
    setState({ kind: "loading" });
    const reading = load(namespace, cluster);
    const write =
      typeof ClipboardItem !== "undefined" && typeof navigator.clipboard?.write === "function"
        ? writeWhileReading(reading)
        : Promise.reject(new Error("no ClipboardItem"));
    void write.then(
      () => setState({ kind: "copied" }),
      () => fallback(reading),
    );
  };
  const fallback = async (reading: Promise<string>) => {
    let text: string;
    try {
      text = await reading;
    } catch (error) {
      setState({ kind: "failed", error });
      return;
    }
    try {
      await navigator.clipboard.writeText(text);
      setState({ kind: "copied" });
    } catch {
      setState({ kind: "manual", text });
    }
  };

  const api = state.kind === "failed" && state.error instanceof ApiError ? state.error : null;
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          onClick={copy}
          disabled={state.kind === "loading"}
          aria-busy={state.kind === "loading"}
          aria-label={m.incident_summary_copy_label({ cluster })}
          aria-describedby={flavourId}
          className="h-8 shrink-0 rounded-control border border-line-strong px-2 text-label hover:bg-canvas disabled:opacity-60"
        >
          {m.incident_summary_copy()}
        </button>
        <span id={flavourId} className="text-caption text-muted">
          {m.incident_summary_flavour()}
        </span>
        <span role="status" className="text-caption text-muted">
          {state.kind === "loading"
            ? m.incident_summary_copying()
            : state.kind === "copied"
              ? m.incident_summary_copied()
              : state.kind === "manual"
                ? m.incident_summary_manual()
                : ""}
        </span>
      </div>
      {state.kind === "failed" && (
        <p role="alert" className="health rounded-control px-2 py-1 text-label" data-health="critical">
          {m.incident_summary_failed()}{" "}
          {api?.problem?.detail ?? (state.error instanceof Error ? state.error.message : String(state.error))}
          {api?.requestId && <> {m.request_id({ id: api.requestId })}</>}
        </p>
      )}
      {state.kind === "manual" && (
        <textarea
          ref={area}
          readOnly
          rows={8}
          value={state.text}
          aria-label={m.incident_summary_text({ cluster })}
          className="w-full rounded-control border border-line bg-canvas px-2 py-1 font-code text-label"
        />
      )}
    </div>
  );
}
