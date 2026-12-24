import { useEffect, useState } from "react";
import { api, type History as Past, type PastCleanup } from "../api";
import { PathList } from "../components/PathList";
import { Button, Heading, Notice } from "../components/ui";
import { errorText, formatCount, formatDateTime, formatSize } from "../lib/format";

const states: Record<string, string> = {
  cancelled: "You cancelled it. This is what was already done.",
  running: "Still running.",
  interrupted: "It has no end in the log. The app or the PC may have stopped before it finished.",
};

export function History() {
  const [past, setPast] = useState<Past | null>(null);
  const [error, setError] = useState("");
  const load = () => {
    setError("");
    api.history().then(setPast, (e) => setError(errorText(e)));
  };
  useEffect(load, []);
  return (
    <div className="flex flex-col gap-5 px-8 pt-8 pb-6">
      <Heading title="History">What this app removed in the last 30 days. The list is kept only on this PC and contains file paths.</Heading>
      {error && <Notice tone="danger" action={<Button onClick={load}>Try again</Button>}>{error}</Notice>}
      {!!past?.unread && <Notice tone="warn">{formatCount(past.unread, "line")} in the log couldn't be read, so this list may be incomplete.</Notice>}
      {past?.cleanups.length === 0 && <p className="rounded-lg border border-line bg-surface px-5 py-6 text-quiet">Nothing was removed yet. Every cleanup is listed here afterwards.</p>}
      <ul className="flex flex-col gap-3">
        {past?.cleanups.map((c) => <Cleanup key={c.id} cleanup={c} />)}
      </ul>
    </div>
  );
}

function Cleanup({ cleanup }: { cleanup: PastCleanup }) {
  const [shown, setShown] = useState<"" | "done" | "skipped">("");
  const total = (key: "removed" | "freed" | "moved" | "movedSize" | "skipped") => cleanup.parts.reduce((sum, p) => sum + p[key], 0);
  const when = formatDateTime(cleanup.start);
  const [moved, skipped, done] = [total("moved"), total("skipped"), total("removed") + total("moved")];
  const toggle = (part: "done" | "skipped") => setShown(shown === part ? "" : part);
  return (
    <li className="flex flex-col gap-3 rounded-lg border border-line bg-surface px-5 py-4">
      <div className="flex items-start justify-between gap-6">
        <div>
          <h2 className="font-semibold">{when}</h2>
          {states[cleanup.state] && <p className="text-warn">{states[cleanup.state]}</p>}
          <ul className="mt-1 text-quiet">
            {cleanup.parts.map((p) => <li key={p.name}><span className="text-ink">{p.name}:</span> {describe(p)}</li>)}
            {cleanup.parts.length === 0 && <li>Nothing was removed.</li>}
          </ul>
        </div>
        <p className="min-w-28 text-right tabular-nums">
          <strong className="block font-display text-base font-semibold">{formatSize(moved > 0 ? total("movedSize") : total("freed"))}</strong>
          <span className="text-quiet">{moved > 0 ? "moved to the Recycle Bin" : "freed"}</span>
        </p>
      </div>
      {(done > 0 || skipped > 0) && (
        <div className="flex gap-2">
          {done > 0 && <Button aria-expanded={shown === "done"} aria-label={`Removed files, ${when}`} onClick={() => toggle("done")}>{shown === "done" ? "Hide" : "Show"} removed files</Button>}
          {skipped > 0 && <Button aria-expanded={shown === "skipped"} aria-label={`Items left in place, ${when}`} onClick={() => toggle("skipped")}>{shown === "skipped" ? "Hide" : "Show"} items left in place</Button>}
        </div>
      )}
      {shown && <PathList key={shown} id={`history ${cleanup.id} ${shown}`} label={`${shown === "done" ? "Removed files" : "Items left in place"}, ${when}`} load={(offset, limit) => api.historyLines(cleanup.id, shown === "skipped", offset, limit)} />}
    </li>
  );
}

function describe(p: PastCleanup["parts"][number]) {
  const parts = [
    p.tool && `cleaned by the tool itself, about ${formatSize(p.freed)} freed`,
    p.removed > 0 && `${formatCount(p.removed, "file")} removed, ${formatSize(p.freed)} freed`,
    p.moved > 0 && `${formatCount(p.moved, "file")} moved to the Recycle Bin, ${formatSize(p.movedSize)}`,
    p.skipped > 0 && `${formatCount(p.skipped, "item")} left in place`,
  ].filter(Boolean);
  return parts.length ? parts.join(", ") : "nothing removed";
}
