import type { ScanProgress } from "../api";
import { Button } from "../components/ui";
import { formatCount, formatSize } from "../lib/format";

export function Scanning({ path, progress, cancelling, onCancel }: { path: string; progress: ScanProgress | null; cancelling: boolean; onCancel: () => void }) {
  return (
    <section aria-label="Scan progress" className="border-b border-line bg-accent-soft px-8 py-4">
      <div className="flex items-center justify-between gap-6">
        <div className="min-w-0">
          <p className="font-semibold">{cancelling ? "Stopping…" : `Scanning ${path}`}</p>
          <p className="tabular-nums">
            {formatCount(progress?.files ?? 0, "file")}, {formatSize(progress?.sizeOnDisk ?? 0)} so far
          </p>
        </div>
        <Button onClick={onCancel} disabled={cancelling}>Cancel</Button>
      </div>
      <p className="mt-1 truncate text-xs text-quiet" title={progress?.folder}>{progress?.folder || "Starting…"}</p>
    </section>
  );
}
