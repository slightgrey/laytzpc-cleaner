// Parts that the Clean Up and Developer screens share.
import { useState, type ReactNode } from "react";
import { api, type CleanProgress, type PathRow } from "../api";
import { formatCount, formatSize } from "../lib/format";
import type { Page } from "../lib/pages";
import { PathList } from "./PathList";
import { Button } from "./ui";

interface WorkingProps {
  title: string;
  done?: string; // what happened to the counted files; without it no count is shown
  progress: CleanProgress | null;
  stopping: boolean;
  stop: () => void;
}

export function Working({ title, done, progress, stopping, stop }: WorkingProps) {
  return (
    <section aria-label={title} className="flex items-center justify-between gap-6 rounded-lg border border-line bg-accent-soft px-5 py-4">
      <div>
        <p className="font-semibold">{stopping ? "Stopping after the current file…" : `${title}…`}</p>
        {done && <p className="tabular-nums">{formatCount(progress?.items ?? 0, "file")} {done}, {formatSize(progress?.bytes ?? 0)}</p>}
      </div>
      <Button onClick={stop} disabled={stopping}>Cancel</Button>
    </section>
  );
}

export function Footer({ children }: { children: ReactNode }) {
  return <div className="sticky bottom-0 -mx-8 mt-auto -mb-6 flex items-center justify-between gap-4 border-t border-line bg-page px-8 py-3">{children}</div>;
}

/** A button that shows and hides the files of one part of a preview. */
export function FileToggle({ id, name, load }: { id: string; name: string; load: (offset: number, limit: number) => Promise<Page<PathRow>> }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button className="w-fit" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? "Hide files" : "Show files"}</Button>
      {open && <PathList id={id} label={`Files in ${name}`} load={load} />}
    </>
  );
}

interface Report {
  preview: number;
  category: string;
  removed: number;
  freed: number;
  skipped: number;
}

/** What a cleanup did in one category, with the reasons for anything it left. */
export function ResultItem({ name, item, report, partly }: { name: string; item: string; report: Report; partly?: ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <li className="flex flex-col gap-3 rounded-lg border border-line bg-surface px-5 py-4">
      <div className="flex items-center justify-between gap-6">
        <div>
          <h2 className="font-semibold">{name}</h2>
          <p className="tabular-nums text-quiet">
            {formatCount(report.removed, item)} removed, {formatSize(report.freed)} freed{report.skipped > 0 && `, ${formatCount(report.skipped, "item")} left in place`}
          </p>
          {report.skipped > 0 && partly}
        </div>
        {report.skipped > 0 && <Button aria-expanded={open} onClick={() => setOpen(!open)}>{open ? "Hide reasons" : "Show reasons"}</Button>}
      </div>
      {open && <PathList id={`skipped ${report.preview} ${report.category}`} label={`Items left in place in ${name}`} load={(offset, limit) => api.cleanSkipped(report.preview, report.category, offset, limit)} />}
    </li>
  );
}
