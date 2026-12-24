import { useState } from "react";
import { api, type RecyclePlan, type RecycleResults } from "../api";
import { errorText, formatCount, formatSize } from "../lib/format";
import { Button, Dialog, Notice } from "./ui";

/** Asks before moving picked files to the Recycle Bin, then shows what happened. */
export function RecycleDialog({ plan, onClose, onMoved }: { plan: RecyclePlan; onClose: () => void; onMoved: (results: RecycleResults) => void }) {
  const [moving, setMoving] = useState(false);
  const [error, setError] = useState("");
  const move = async () => {
    setMoving(true);
    try {
      onMoved(await api.recycle(plan.number));
    } catch (e) {
      setError(errorText(e));
    }
    setMoving(false);
  };
  const ready = plan.files.filter((f) => !f.blocked);
  const blocked = plan.files.filter((f) => f.blocked);
  return (
    <Dialog
      title={plan.count ? `Move ${formatCount(plan.count, "file")} to the Recycle Bin?` : "These files can't be moved"}
      onCancel={() => !moving && onClose()}
      actions={plan.count > 0 && !error && <Button look="danger" disabled={moving} onClick={move}>{moving ? "Moving…" : `Move ${formatSize(plan.size)}`}</Button>}
    >
      {error && <Notice tone="danger">{error}</Notice>}
      {plan.synced > 0 && (
        <Notice tone="warn">
          <strong>{plan.synced === 1 ? "1 of these files is" : `${plan.synced.toLocaleString("en-US")} of these files are`} synced with the cloud.</strong> Moving {plan.synced === 1 ? "it" : "them"} to the Recycle Bin also removes {plan.synced === 1 ? "it" : "them"} from the cloud and from your other devices.
        </Notice>
      )}
      {plan.count > 0 && <p>You can restore them from the Recycle Bin. The space is only free again after you empty it.</p>}
      {ready.length > 0 && (
        <ul tabIndex={0} aria-label="Files to move" className="max-h-48 divide-y divide-line overflow-y-auto rounded-md border border-line">
          {ready.map((f) => (
            <li key={f.path} className="flex justify-between gap-4 px-3 py-1.5">
              <span className="break-all">{f.path}{f.synced && <span className="text-warn"> (synced)</span>}</span>
              <span className="shrink-0 tabular-nums text-quiet">{formatSize(f.size)}</span>
            </li>
          ))}
        </ul>
      )}
      {blocked.length > 0 && (
        <div>
          <p className="font-semibold">Left in place</p>
          <ul tabIndex={0} aria-label="Files left in place" className="max-h-40 overflow-y-auto">
            {blocked.map((f) => <li key={f.path} className="py-1 break-all">{f.path}<span className="block text-quiet">{f.blocked}</span></li>)}
          </ul>
        </div>
      )}
    </Dialog>
  );
}
