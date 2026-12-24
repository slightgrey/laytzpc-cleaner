import { useCallback, useEffect, useMemo, useState } from "react";
import { api, type Category, type CleanProgress, type Preview } from "../api";
import { combine, recycleBin, select, type Finding } from "./cleanup";
import { errorText } from "./format";

export type Stage = "start" | "checking" | "ready" | "cleaning" | "done";

/** Everything the Clean Up screen knows about one drive, such as "C:". It lives above the screens, so that
 * looking at another screen doesn't lose a preview or a running cleanup. */
export function useCleanup(drive: string) {
  const [stage, setStage] = useState<Stage>("start");
  const [categories, setCategories] = useState<Category[]>([]);
  const [found, setFound] = useState<ReadonlyMap<string, Finding>>(new Map());
  const [chosen, setChosen] = useState<ReadonlySet<string>>(new Set());
  const [progress, setProgress] = useState<CleanProgress | null>(null);
  const [stopping, setStopping] = useState(false);
  const [results, setResults] = useState<ReturnType<typeof combine> | null>(null);
  const [error, setError] = useState("");
  const [adminError, setAdminError] = useState("");

  useEffect(() => {
    api.categories().then(
      (list) => {
        setCategories(list);
        setChosen(new Set(list.filter((c) => c.defaultEnabled).map((c) => c.id)));
      },
      (e) => setError(errorText(e)),
    );
    const offProgress = api.onCleanProgress(setProgress);
    return offProgress;
  }, []);

  // What the admin helper found stops being valid when the helper closes.
  useEffect(() => api.onAdminEnded(() => setFound((old) => new Map([...old].filter(([id]) => !categories.some((c) => c.admin && c.id === id))))), [categories]);

  // What was found on one drive says nothing about another. This happens while
  // rendering, so that no screen ever shows one drive's files as another's.
  // The user can't switch while a check or cleanup runs.
  const [shown, setShown] = useState(drive);
  if (shown !== drive) {
    setShown(drive);
    setFound(new Map());
    setResults(null);
    setError("");
    setAdminError("");
    setStage("start");
  }

  const add = (preview: Preview) => setFound((old) => new Map([...old, ...preview.found.map((f): [string, Finding] => [f.category, { ...f, preview: preview.number }])]));

  const begin = (next: Stage) => {
    setError("");
    setProgress(null);
    setStopping(false);
    setStage(next);
  };

  const check = useCallback(async () => {
    begin("checking");
    setResults(null);
    try {
      add(await api.check(`${drive}\\`));
      setStage("ready");
    } catch (e) {
      setError(errorText(e));
      setFound(new Map());
      setStage("start");
    }
  }, [drive]);

  /** Shows the Windows admin prompt, unless permission was already given. */
  const checkAdmin = async () => {
    begin("checking");
    setAdminError("");
    try {
      add(await api.checkAdmin());
    } catch (e) {
      setAdminError(errorText(e));
    }
    setStage("ready");
  };

  const selection = useMemo(() => select(categories, found, chosen), [categories, found, chosen]);

  /** Runs after the user confirmed. emptyBin is a confirmation of its own. */
  const clean = async (emptyBin: boolean) => {
    begin("cleaning");
    const byPreview = new Map<number, string[]>();
    for (const { id } of selection.categories) {
      if (id === recycleBin && !emptyBin) continue;
      const preview = found.get(id)!.preview;
      byPreview.set(preview, [...(byPreview.get(preview) ?? []), id]);
    }
    const all = [];
    try {
      for (const [preview, ids] of byPreview) {
        const result = await api.clean(preview, ids, ids.includes(recycleBin));
        all.push(result);
        if (result.cancelled) break;
      }
    } catch (e) {
      setError(errorText(e));
    }
    void api.endAdmin();
    setFound(new Map());
    setResults(all.length ? combine(all) : null);
    setStage(all.length ? "done" : "start");
  };

  const choose = (id: string, on: boolean) => {
    const next = new Set(chosen);
    if (on) next.add(id);
    else next.delete(id);
    setChosen(next);
  };

  const stop = () => {
    setStopping(true);
    void api.cancelClean();
  };

  return { drive, stage, categories, found, chosen, choose, selection, progress, stopping, stop, results, error, setError, adminError, check, checkAdmin, clean };
}

export type Cleanup = ReturnType<typeof useCleanup>;
