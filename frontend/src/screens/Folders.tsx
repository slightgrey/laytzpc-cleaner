import { useVirtualizer } from "@tanstack/react-virtual";
import { useEffect, useRef, useState } from "react";
import { api, type FolderRow, type ScanSummary } from "../api";
import { icons } from "../components/icons";
import { ItemActions } from "../components/ItemActions";
import { Bar, Heading, Notice } from "../components/ui";
import { errorText, formatCount, formatSize } from "../lib/format";
import { flatten, type Loaded } from "../lib/tree";

const pageSize = 200;

export function Folders({ summary }: { summary: ScanSummary }) {
  const root: FolderRow = { id: 0, name: summary.root, sizeOnDisk: summary.sizeOnDisk, files: summary.files, subfolders: 1 };
  const [loaded, setLoaded] = useState<Loaded>(new Map());
  const [open, setOpen] = useState<ReadonlySet<number>>(new Set([0]));
  const [error, setError] = useState<unknown>(null);
  const scroller = useRef<HTMLDivElement>(null);

  const load = async (folder: number, offset: number) => {
    try {
      const page = await api.subfolders(summary.scan, folder, offset, pageSize);
      setLoaded((old) => {
        const before = old.get(folder)?.rows.slice(0, offset) ?? [];
        return new Map(old).set(folder, { rows: [...before, ...page.rows], total: page.total });
      });
    } catch (e) {
      setError(e);
    }
  };
  useEffect(() => void load(0, 0), []);

  const toggle = (folder: FolderRow) => {
    const next = new Set(open);
    if (!next.delete(folder.id)) {
      next.add(folder.id);
      if (!loaded.has(folder.id)) void load(folder.id, 0);
    }
    setOpen(next);
  };

  const lines = flatten(root, loaded, open);
  const rows = useVirtualizer({ count: lines.length, getScrollElement: () => scroller.current, estimateSize: () => 40, overscan: 12 });

  return (
    <div className="flex h-full flex-col gap-4 px-8 pt-8 pb-6">
      <Heading title="Folders">Largest first. Sizes include everything inside each folder.</Heading>
      {error != null && <Notice tone="danger">{errorText(error)}</Notice>}
      <div ref={scroller} className="min-h-0 flex-1 overflow-y-auto rounded-lg border border-line bg-surface">
        <div role="tree" aria-label="Folders" className="relative" style={{ height: rows.getTotalSize() }}>
          {rows.getVirtualItems().map((v) => {
            const line = lines[v.index]!;
            const style = { height: v.size, transform: `translateY(${v.start}px)` };
            const indent = { paddingLeft: 12 + line.depth * 20 };
            if (line.kind === "more") {
              return (
                <div key={`more-${line.parent}`} className="absolute inset-x-0 top-0 flex items-center" style={{ ...style, ...indent }}>
                  <button type="button" className="rounded px-7 font-medium text-accent hover:underline" onClick={() => load(line.parent, line.shown)}>
                    Show more ({formatCount(line.left, "smaller folder")} left)
                  </button>
                </div>
              );
            }
            const { folder } = line;
            const isOpen = open.has(folder.id);
            return (
              <div key={folder.id} role="treeitem" aria-level={line.depth + 1} aria-expanded={folder.subfolders ? isOpen : undefined} aria-label={`${folder.name}, ${formatSize(folder.sizeOnDisk)}`} className="absolute inset-x-0 top-0 grid grid-cols-[minmax(0,1fr)_120px_90px_110px_72px] items-center gap-3 border-b border-line/60 pr-4 hover:bg-raised" style={{ ...style, ...indent }}>
                <div className="flex min-w-0 items-center gap-1.5">
                  {folder.subfolders ? (
                    <button type="button" aria-label={`${isOpen ? "Close" : "Open"} ${folder.name}`} className="inline-flex size-6 shrink-0 items-center justify-center rounded text-quiet hover:bg-accent-soft" onClick={() => toggle(folder)}>
                      {isOpen ? icons.open : icons.closed}
                    </button>
                  ) : (
                    <span className="size-6 shrink-0" />
                  )}
                  <span className="truncate font-medium" title={folder.name}>{folder.name}</span>
                </div>
                <Bar part={folder.sizeOnDisk} whole={line.parentSize} />
                <span className="text-right font-semibold tabular-nums">{formatSize(folder.sizeOnDisk)}</span>
                <span className="text-right text-xs tabular-nums text-quiet">{formatCount(folder.files, "file")}</span>
                <ItemActions item={{ scan: summary.scan, id: folder.id, folder: true }} name={folder.name} onError={setError} />
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}
