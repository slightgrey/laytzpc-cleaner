import { useVirtualizer } from "@tanstack/react-virtual";
import { useDeferredValue, useEffect, useRef, useState } from "react";
import { api, type FilePage, type FileQuery, type FileRow, type ScanSummary } from "../api";
import { ItemActions } from "../components/ItemActions";
import { Button, Heading, Notice, Select } from "../components/ui";
import { errorText, formatCount, formatDate, formatSize, kinds, lengthDiffers } from "../lib/format";
import { usePagedList } from "../lib/usePagedList";

const MB = 1024 * 1024;
const sizes: [string, string][] = [["0", "Any size"], [String(MB), "1 MB"], [String(10 * MB), "10 MB"], [String(100 * MB), "100 MB"], [String(500 * MB), "500 MB"], [String(1024 * MB), "1 GB"], [String(5120 * MB), "5 GB"]];
const ages: [string, string][] = [["0", "Any time"], ["30", "30 days ago"], ["90", "3 months ago"], ["180", "6 months ago"], ["365", "1 year ago"], ["730", "2 years ago"]];

export const defaultQuery: FileQuery = { minSize: 100 * MB, kind: "", olderThanDays: 0, search: "", sort: "size", ascending: false };

// Browsers can't show elements taller than about 33 million pixels.
const rowHeight = 44;
const maxRows = 700_000;

const columns: [key: string, title: string, className: string][] = [
  ["name", "Name", ""],
  ["path", "Folder", ""],
  ["size", "Size on disk", "justify-end text-right"],
  ["kind", "Type", ""],
  ["modified", "Modified", ""],
];
const grid = "grid grid-cols-[minmax(160px,3fr)_minmax(140px,3fr)_120px_96px_110px_72px] items-center gap-3 px-4";

export function BigFiles({ summary, query, onQuery }: { summary: ScanSummary; query: FileQuery; onQuery: (query: FileQuery) => void }) {
  const search = useDeferredValue(query.search);
  const [settled, setSettled] = useState(search);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(search), 200);
    return () => clearTimeout(timer);
  }, [search]);
  const active = { ...query, search: settled };
  const list = usePagedList<FileRow, FilePage>(`${summary.scan} ${JSON.stringify(active)}`, (offset, limit) => api.files(summary.scan, active, offset, limit));
  const [error, setError] = useState<unknown>(null);
  const scroller = useRef<HTMLDivElement>(null);
  const count = Math.min(list?.total ?? 0, maxRows);
  const rows = useVirtualizer({ count, getScrollElement: () => scroller.current, estimateSize: () => rowHeight, overscan: 12 });
  const visible = rows.getVirtualItems();
  const from = visible[0]?.index ?? 0;
  const to = visible.at(-1)?.index ?? 0;
  useEffect(() => {
    list?.want(from, to);
  }, [list, from, to]);
  useEffect(() => {
    // Newer WebView2 versions return a promise here, which an effect must not return.
    void scroller.current?.scrollTo({ top: 0 });
  }, [list]);

  const set = (change: Partial<FileQuery>) => onQuery({ ...query, ...change });
  const sortBy = (key: string) => set(query.sort === key ? { ascending: !query.ascending } : { sort: key, ascending: key !== "size" && key !== "modified" });
  const problem = error ?? list?.error;

  return (
    <div className="flex h-full flex-col gap-4 px-8 pt-8 pb-6">
      <Heading title="Big files" aside={list?.first && <p className="tabular-nums text-quiet" role="status">{formatCount(list.total, "file")}, {formatSize(list.first.sizeOnDisk)} on disk</p>} />
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex min-w-48 flex-1 flex-col gap-1 text-xs text-quiet">
          Search by name
          <input type="search" value={query.search} onChange={(e) => set({ search: e.target.value })} className="h-9 rounded-md border border-line bg-surface px-3 text-sm text-ink" />
        </label>
        <Select label="At least" options={sizes} value={query.minSize} onChange={(e) => set({ minSize: Number(e.target.value) })} />
        <Select label="Type" options={[["", "All types"], ...Object.entries(kinds)]} value={query.kind} onChange={(e) => set({ kind: e.target.value })} />
        <Select label="Last changed before" options={ages} value={query.olderThanDays} onChange={(e) => set({ olderThanDays: Number(e.target.value) })} />
      </div>
      {problem != null && <Notice tone="danger" action={<Button onClick={() => { setError(null); list?.want(from, to); }}>Try again</Button>}>{errorText(problem)}</Notice>}
      <div role="table" aria-label="Big files" aria-rowcount={list?.total ?? 0} className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-lg border border-line bg-surface">
        <div role="rowgroup" className="border-b border-line bg-raised [scrollbar-gutter:stable] overflow-hidden">
          <div role="row" className={`${grid} h-10 text-xs font-semibold text-quiet`}>
            {columns.map(([key, title, className]) => {
              const on = query.sort === key;
              return (
                <div key={key} role="columnheader" aria-sort={on ? (query.ascending ? "ascending" : "descending") : "none"} className={`flex ${className}`}>
                  <button type="button" className="rounded hover:text-ink" onClick={() => sortBy(key)}>
                    {title} <span aria-hidden>{on ? (query.ascending ? "↑" : "↓") : ""}</span>
                  </button>
                </div>
              );
            })}
            <div role="columnheader"><span className="sr-only">Actions</span></div>
          </div>
        </div>
        <div ref={scroller} role="rowgroup" className="min-h-0 flex-1 overflow-y-auto [scrollbar-gutter:stable]">
          <div className="relative" style={{ height: rows.getTotalSize() }}>
            {visible.map((v) => (
              <div key={v.key} role="row" aria-rowindex={v.index + 1} className={`${grid} absolute inset-x-0 top-0 border-b border-line/60 hover:bg-raised`} style={{ height: rowHeight, transform: `translateY(${v.start}px)` }}>
                <Row file={list?.row(v.index)} scan={summary.scan} onError={setError} />
              </div>
            ))}
          </div>
          {list?.first && list.total === 0 && <p className="p-8 text-center text-quiet">No files match. Try a smaller size or fewer filters.</p>}
          {list && list.total > maxRows && <p className="p-4 text-center text-quiet">Showing the first {maxRows.toLocaleString("en-US")} files. Use the filters to narrow the list.</p>}
        </div>
      </div>
    </div>
  );
}

function Row({ file, scan, onError }: { file: FileRow | undefined; scan: number; onError: (error: unknown) => void }) {
  if (!file) return <div role="cell" className="text-quiet">Loading…</div>;
  return (
    <>
      <div role="cell" className="truncate font-medium" title={file.name}>{file.name}</div>
      <div role="cell" className="truncate text-quiet" title={file.folder}>{file.folder}</div>
      <div role="cell" className="text-right leading-tight tabular-nums">
        {file.onlineOnly ? <span>Online only</span> : <span className="font-semibold">{formatSize(file.sizeOnDisk)}</span>}
        {(file.onlineOnly || lengthDiffers(file.size, file.sizeOnDisk)) && <span className="block text-xs text-quiet">{formatSize(file.size)} long</span>}
        {file.repeatLink && <span className="block text-xs text-quiet" title="Another name for a file that is already counted">Counted once</span>}
      </div>
      <div role="cell">{kinds[file.kind] ?? "Other"}</div>
      <div role="cell" className="tabular-nums text-quiet">{formatDate(file.modified)}</div>
      <div role="cell"><ItemActions item={{ scan, id: file.id, folder: false }} name={file.name} onError={onError} /></div>
    </>
  );
}
