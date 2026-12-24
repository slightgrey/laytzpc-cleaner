import { useEffect, useState } from "react";
import { api, type ScanSummary, type SkippedFolder } from "../api";
import { Button, Heading, Notice } from "../components/ui";
import { driveOf, errorText } from "../lib/format";

export function Skipped({ summary, onBack }: { summary: ScanSummary; onBack: () => void }) {
  const [folders, setFolders] = useState<SkippedFolder[] | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    api.skippedFolders(summary.scan).then(setFolders, (e) => setError(errorText(e)));
  }, [summary.scan]);
  return (
    <div className="flex h-full flex-col gap-4 px-8 pt-8 pb-6">
      <Heading title={`Folders on drive ${driveOf(summary.root)} that couldn't be read`} aside={<Button onClick={onBack}>Back</Button>}>
        Their sizes are not in the totals. This is normal for folders that belong to Windows or to another user.
      </Heading>
      {error && <Notice tone="danger">{error}</Notice>}
      <ul className="min-h-0 flex-1 divide-y divide-line overflow-y-auto rounded-lg border border-line bg-surface">
        {folders?.map((f) => (
          <li key={f.path} className="px-4 py-2.5">
            <p className="selectable font-medium break-all">{f.path}</p>
            <p className="text-quiet">{f.reason}</p>
          </li>
        ))}
      </ul>
    </div>
  );
}
