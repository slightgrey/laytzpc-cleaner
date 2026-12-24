import { useEffect, useState } from "react";
import { api, type Drive, type ScanSummary } from "../api";
import { Bar, Button, Heading, Notice } from "../components/ui";
import { driveOf, errorText, formatCount, formatDuration, formatSize } from "../lib/format";

interface HomeProps {
  scans: ReadonlyMap<string, ScanSummary>;
  scanning: boolean;
  cleaning: string; // the drive that is being cleaned, or ""
  onScan: (path: string) => void;
  onCleanUp: (drive: string) => void;
  onSkipped: (drive: string) => void;
}

export function Home({ scans, scanning, cleaning, onScan, onCleanUp, onSkipped }: HomeProps) {
  const [drives, setDrives] = useState<Drive[] | null>(null);
  const [removable, setRemovable] = useState(false);
  const [error, setError] = useState("");

  const load = () => {
    api.drives().then(setDrives, (e) => setError(errorText(e)));
  };
  useEffect(load, []);

  const choose = async () => {
    try {
      const path = await api.chooseFolder();
      if (path) onScan(path);
    } catch (e) {
      setError(errorText(e));
    }
  };
  const shown = drives?.filter((d) => removable || !d.removable) ?? [];
  const hidden = drives?.filter((d) => d.removable).length ?? 0;

  return (
    <div className="flex flex-col gap-6 p-8">
      <Heading title="What's using your disk space?" aside={<Button onClick={choose} disabled={scanning}>Scan a folder…</Button>}>
        Scan a drive to see its largest files and folders. Every scanned drive gets its own menu on the left. Scanning only looks. It never changes or deletes anything.
      </Heading>
      {error && <Notice tone="danger" action={<Button onClick={() => { setError(""); load(); }}>Try again</Button>}>{error}</Notice>}
      <ul className="flex flex-col divide-y divide-line rounded-lg border border-line bg-surface">
        {shown.map((d) => {
          const letter = driveOf(d.root);
          const scan = scans.get(letter);
          const again = scan && scan.root.length === 3 ? "Scan again" : "Scan";
          const used = d.total - d.free;
          return (
            <li key={d.root} className="grid grid-cols-[1fr_auto] items-center gap-x-8 gap-y-3 px-5 py-4">
              <div className="flex items-baseline justify-between gap-4">
                <h2 className="text-base font-semibold">
                  {d.label || (d.removable ? "Removable drive" : "Local drive")} <span className="font-normal text-quiet">({letter})</span>
                </h2>
                <p className="tabular-nums">
                  <strong className="font-semibold">{formatSize(d.free)} free</strong>
                  <span className="text-quiet"> of {formatSize(d.total)}</span>
                </p>
              </div>
              <div className="row-span-2 flex gap-2">
                <Button disabled={cleaning !== "" && cleaning !== letter} title={cleaning && cleaning !== letter ? `Wait until drive ${cleaning} is done.` : undefined} onClick={() => onCleanUp(letter)} aria-label={`Clean up ${letter}`}>Clean up</Button>
                <Button look="primary" disabled={scanning} onClick={() => onScan(d.root)} aria-label={`${again} ${letter}`}>{again}</Button>
              </div>
              <div className="flex items-center gap-3">
                <Bar part={used} whole={d.total} />
                <span className="shrink-0 text-xs tabular-nums text-quiet">{formatSize(used)} used</span>
              </div>
              {scan && (
                <p className="col-span-2 text-xs break-words text-quiet">
                  {scan.incomplete ? "Incomplete scan" : scan.root.length > 3 ? `Scanned ${scan.root}` : "Scanned"}: {formatCount(scan.files, "file")}, {formatSize(scan.sizeOnDisk)} on disk, in {formatDuration(scan.seconds)}.{" "}
                  {scan.skipped > 0 && <button type="button" className="rounded font-medium text-accent hover:underline" onClick={() => onSkipped(letter)}>{formatCount(scan.skipped, "folder")} not read</button>}
                </p>
              )}
            </li>
          );
        })}
        {drives && shown.length === 0 && <li className="px-5 py-6 text-quiet">No drives found. Use "Scan a folder" instead.</li>}
      </ul>
      {hidden > 0 && (
        <label className="flex w-fit items-center gap-2">
          <input type="checkbox" className="size-4 accent-accent" checked={removable} onChange={(e) => setRemovable(e.target.checked)} />
          Show removable drives ({hidden})
        </label>
      )}
    </div>
  );
}
