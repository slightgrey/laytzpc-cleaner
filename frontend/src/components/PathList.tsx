import { useVirtualizer } from "@tanstack/react-virtual";
import { useEffect, useRef } from "react";
import type { PathRow } from "../api";
import { errorText, formatSize } from "../lib/format";
import type { Page } from "../lib/pages";
import { usePagedList } from "../lib/usePagedList";
import { Notice } from "./ui";

const maxRows = 700_000; // see BigFiles

/** A long list of files, loaded as the user scrolls. */
export function PathList({ id, label, load }: { id: string; label: string; load: (offset: number, limit: number) => Promise<Page<PathRow>> }) {
  const list = usePagedList<PathRow, Page<PathRow>>(id, load);
  const scroller = useRef<HTMLDivElement>(null);
  const count = Math.min(list?.total ?? 0, maxRows);
  const height = list?.first?.rows.some((r) => r.reason) ? 48 : 32;
  const rows = useVirtualizer({ count, getScrollElement: () => scroller.current, estimateSize: () => height, overscan: 10 });
  const visible = rows.getVirtualItems();
  const from = visible[0]?.index ?? 0;
  const to = visible.at(-1)?.index ?? 0;
  useEffect(() => list?.want(from, to), [list, from, to]);
  useEffect(() => rows.measure(), [rows, height]);
  if (list?.error) return <Notice tone="danger">{errorText(list.error)}</Notice>;
  return (
    <div ref={scroller} tabIndex={0} role="region" aria-label={label} className="max-h-72 overflow-y-auto rounded-md border border-line bg-surface">
      <ul className="relative" style={{ height: rows.getTotalSize() }}>
        {visible.map((v) => {
          const row = list?.row(v.index);
          return (
            <li key={v.key} aria-setsize={count} aria-posinset={v.index + 1} className="absolute inset-x-0 top-0 flex flex-col justify-center border-b border-line/60 px-3" style={{ height, transform: `translateY(${v.start}px)` }}>
              <span className="flex items-baseline justify-between gap-4">
                {row ? <Path path={row.path} /> : <span className="text-quiet">Loading…</span>}
                {row && !row.reason && <span className="shrink-0 text-xs tabular-nums text-quiet">{row.path.endsWith("\\") ? "Folder" : formatSize(row.size)}</span>}
              </span>
              {row?.reason && <span className="truncate text-xs text-quiet" title={row.reason}>{row.reason}</span>}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

/** Shortens the folder before the name, because the name says the most. */
function Path({ path }: { path: string }) {
  const cut = path.replace(/\\$/, "").lastIndexOf("\\") + 1;
  return (
    <span className="flex min-w-0" title={path}>
      <span className="truncate">{path.slice(0, cut)}</span>
      <span className="max-w-[70%] shrink-0 truncate">{path.slice(cut)}</span>
    </span>
  );
}
