import { useDeferredValue, useEffect, useState, type KeyboardEvent } from "react";
import { api, type FilePage, type FileQuery, type FileRow, type RecyclePlan, type RecycleResults, type ScanSummary } from "../api";
import { ItemActions } from "../components/ItemActions";
import { RecycleDialog } from "../components/RecycleDialog";
import { Button, Heading, Notice, Select } from "../components/ui";
import { driveOf, errorText, formatCount, formatDate, formatSize, kinds, lengthDiffers, scannedPart } from "../lib/format";
import { usePagedList } from "../lib/usePagedList";
import { useRows } from "../lib/useRows";
import { useKeptFocus } from "../lib/view";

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
const grid = "grid grid-cols-[20px_minmax(160px,3fr)_minmax(140px,3fr)_120px_96px_110px_72px] items-center gap-3 px-4";

/** Files that were ticked, by ID, with their size on disk. */
type Picked = ReadonlyMap<number, number>;
const maxPicked = 1000;

export function BigFiles({ summary, revision, query, onQuery, onMoved }: { summary: ScanSummary; revision: number; query: FileQuery; onQuery: (query: FileQuery) => void; onMoved: (summary: ScanSummary) => void }) {
  const [picked, setPicked] = useState<Picked>(new Map());
  const [plan, setPlan] = useState<RecyclePlan | null>(null);
  const [moved, setMoved] = useState<RecycleResults | null>(null);
  useKeptFocus(`${picked.size === 0} ${moved === null} ${plan === null}`);
  const search = useDeferredValue(query.search);
  const [settled, setSettled] = useState(search);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(search), 200);
    return () => clearTimeout(timer);
  }, [search]);
  const active = { ...query, search: settled };
  const list = usePagedList<FileRow, FilePage>(`${summary.scan} ${revision} ${JSON.stringify(active)}`, (offset, limit) => api.files(summary.scan, active, offset, limit));
  const [error, setError] = useState<unknown>(null);
  const count = Math.min(list?.total ?? 0, maxRows);
  const { scroller, rows, from, to, active: activeRow, reset, onKeyDown, rowProps } = useRows(count, rowHeight);
  useEffect(() => {
    list?.want(from, to);
  }, [list, from, to]);
  useEffect(() => {
    // Newer WebView2 versions return a promise here, which an effect must not return.
    void scroller.current?.scrollTo({ top: 0 });
    reset();
  }, [list]);

  const set = (change: Partial<FileQuery>) => onQuery({ ...query, ...change });
  const sortBy = (key: string) => set(query.sort === key ? { ascending: !query.ascending } : { sort: key, ascending: key !== "size" && key !== "modified" });
  const problem = error ?? list?.error;
  const pick = (file: FileRow, on: boolean) => {
    const next = new Map(picked);
    if (on) next.set(file.id, file.sizeOnDisk);
    else next.delete(file.id);
    setPicked(next);
  };
  const ask = async () => {
    setMoved(null);
    try {
      setPlan(await api.prepareRecycle(summary.scan, [...picked.keys()]));
    } catch (e) {
      setError(e);
    }
  };
  const onRowKey = (e: KeyboardEvent, index: number) => {
    const file = list?.row(index);
    if (e.key !== " " || e.target !== e.currentTarget || !file) return;
    e.preventDefault();
    if (canPick(file, picked)) pick(file, !picked.has(file.id));
  };
  const pickedSize = [...picked.values()].reduce((sum, size) => sum + size, 0);

  return (
    <div className="flex h-full flex-col gap-4 px-8 pt-8 pb-6">
      <Heading title={`Big files on drive ${driveOf(summary.root)}`} aside={list?.first && <p className="tabular-nums text-quiet" role="status">{formatCount(list.total, "file")}, {formatSize(list.first.sizeOnDisk)} on disk</p>}>
        {scannedPart(summary.root)}
      </Heading>
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex min-w-48 flex-1 flex-col gap-1 text-xs text-quiet">
          Search by name
          <input type="search" value={query.search} onChange={(e) => set({ search: e.target.value })} className="h-9 rounded-md border border-line bg-surface px-3 text-sm text-ink" />
        </label>
        <Select label="At least" options={sizes} value={query.minSize} onChange={(e) => set({ minSize: Number(e.target.value) })} />
        <Select label="Type" options={[["", "All types"], ...Object.entries(kinds)]} value={query.kind} onChange={(e) => set({ kind: e.target.value })} />
        <Select label="Last changed before" options={ages} value={query.olderThanDays} onChange={(e) => set({ olderThanDays: Number(e.target.value) })} />
      </div>
      {picked.size > 0 && (
        <div className="flex items-center justify-between gap-4 rounded-md border border-line bg-accent-soft py-2 pr-2 pl-4">
          <p role="status" className="tabular-nums"><strong className="font-semibold">{formatCount(picked.size, "file")}</strong> selected, {formatSize(pickedSize)}</p>
          <div className="flex gap-2">
            <Button onClick={() => setPicked(new Map())}>Clear selection</Button>
            <Button look="primary" onClick={ask}>Move to Recycle Bin…</Button>
          </div>
        </div>
      )}
      {moved && <Moved results={moved} onClose={() => setMoved(null)} />}
      {plan && (
        <RecycleDialog
          plan={plan}
          onClose={() => setPlan(null)}
          onMoved={(results) => {
            setPlan(null);
            setPicked(new Map());
            setMoved(results);
            if (results.summary) onMoved(results.summary);
          }}
        />
      )}
      {problem != null && <Notice tone="danger" action={<Button onClick={() => { setError(null); list?.want(from, to); }}>Try again</Button>}>{errorText(problem)}</Notice>}
      <div role="grid" aria-label="Big files. Use the arrow keys to move, and Space to select." aria-rowcount={(list?.total ?? 0) + 1} className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-lg border border-line bg-surface">
        <div role="rowgroup" className="border-b border-line bg-raised [scrollbar-gutter:stable] overflow-hidden">
          <div role="row" aria-rowindex={1} className={`${grid} h-10 text-xs font-semibold text-quiet`}>
            <div role="columnheader"><span className="sr-only">Select</span></div>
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
        <div ref={scroller} role="rowgroup" tabIndex={-1} onKeyDown={onKeyDown} className="min-h-0 flex-1 overflow-y-auto [scrollbar-gutter:stable]">
          <div className="relative" style={{ height: rows.getTotalSize() }}>
            {rows.getVirtualItems().map((v) => (
              <div key={v.key} role="row" aria-rowindex={v.index + 2} {...rowProps(v.index)} onKeyDown={(e) => onRowKey(e, v.index)} className={`${grid} absolute inset-x-0 top-0 border-b border-line/60 -outline-offset-2 hover:bg-raised`} style={{ height: rowHeight, transform: `translateY(${v.start}px)` }}>
                <Row file={list?.row(v.index)} scan={summary.scan} picked={picked} tabIndex={v.index === activeRow ? 0 : -1} onPick={pick} onError={setError} />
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

function Moved({ results, onClose }: { results: RecycleResults; onClose: () => void }) {
  return (
    <Notice tone={results.skipped.length || results.problem ? "warn" : "info"} action={<Button onClick={onClose}>Close</Button>}>
      {results.moved > 0 && <p><strong>{formatCount(results.moved, "file")} moved to the Recycle Bin</strong> ({formatSize(results.size)}). Empty the Recycle Bin to free the space.</p>}
      {results.problem && <p>{results.problem}</p>}
      {results.skipped.length > 0 && (
        <>
          <p>{formatCount(results.skipped.length, "file")} left in place:</p>
          <ul className="max-h-32 overflow-y-auto">
            {results.skipped.map((f) => <li key={f.path} className="break-all">{f.path}: {f.reason}</li>)}
          </ul>
        </>
      )}
    </Notice>
  );
}

function canPick(file: FileRow, picked: Picked) {
  return !file.blocked && (picked.has(file.id) || picked.size < maxPicked);
}

function Row({ file, scan, picked, tabIndex, onPick, onError }: { file: FileRow | undefined; scan: number; picked: Picked; tabIndex: number; onPick: (file: FileRow, on: boolean) => void; onError: (error: unknown) => void }) {
  if (!file) return <><div role="gridcell" /><div role="gridcell" className="text-quiet">Loading…</div></>;
  const allowed = canPick(file, picked);
  return (
    <>
      <div role="gridcell">
        <input type="checkbox" className="block size-4 accent-accent disabled:cursor-not-allowed disabled:opacity-40" aria-label={`Select ${file.name}`} aria-describedby={file.blocked ? `why-${file.id}` : undefined} title={file.blocked || (!allowed ? "Move the files you already selected first." : undefined)} disabled={!allowed} tabIndex={tabIndex} data-control="select" checked={picked.has(file.id)} onChange={(e) => onPick(file, e.target.checked)} />
      </div>
      <div role="gridcell" className="min-w-0 leading-tight">
        <span className="block truncate font-medium" title={file.name}>{file.name}</span>
        {file.blocked && <span id={`why-${file.id}`} className="block truncate text-xs text-quiet" title={file.blocked}>Can't be moved: {file.blocked}</span>}
      </div>
      <div role="gridcell" className="truncate text-quiet" title={file.folder}>{file.folder}</div>
      <div role="gridcell" className="text-right leading-tight tabular-nums">
        {file.onlineOnly ? <span>Online only</span> : <span className="font-semibold">{formatSize(file.sizeOnDisk)}</span>}
        {(file.onlineOnly || lengthDiffers(file.size, file.sizeOnDisk)) && <span className="block text-xs text-quiet">{formatSize(file.size)} long</span>}
        {file.repeatLink && <span className="block text-xs text-quiet" title="Another name for a file that is already counted">Counted once</span>}
      </div>
      <div role="gridcell">{kinds[file.kind] ?? "Other"}</div>
      <div role="gridcell" className="tabular-nums text-quiet">{formatDate(file.modified)}</div>
      <div role="gridcell"><ItemActions item={{ scan, id: file.id, folder: false }} name={file.name} tabIndex={tabIndex} onError={onError} /></div>
    </>
  );
}
