import { useCallback, useEffect, useMemo, useState } from "react";
import { api, type Category, type CleanProgress } from "../api";
import { combine, recycleBin, select, type Finding } from "./cleanup";
import { errorText } from "./format";

export type Stage = "start" | "checking" | "ready" | "cleaning" | "done";

/** Everything the Clean Up screen knows. It lives above the screens, so that
 * looking at another screen doesn't lose a preview or a running cleanup. */
export function useCleanup() {
  const [stage, setStage] = useState<Stage>("start");
  const [categories, setCategories] = useState<Category[]>([]);
  const [found, setFound] = useState<ReadonlyMap<string, Finding>>(new Map());
  const [chosen, setChosen] = useState<ReadonlySet<string>>(new Set());
  const [progress, setProgress] = useState<CleanProgress | null>(null);
  const [stopping, setStopping] = useState(false);
  const [results, setResults] = useState<ReturnType<typeof combine> | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    api.categories().then(
      (list) => {
        setCategories(list);
        setChosen(new Set(list.filter((c) => c.defaultEnabled).map((c) => c.id)));
      },
      (e) => setError(errorText(e)),
    );
    return api.onCleanProgress(setProgress);
  }, []);

  const begin = (next: Stage) => {
    setError("");
    setProgress(null);
    setStopping(false);
    setStage(next);
  };

  const check = useCallback(async () => {
    begin("checking");
    setResults(null);
    setFound(new Map());
    try {
      const preview = await api.check();
      setFound(new Map(preview.found.map((f) => [f.category, { ...f, preview: preview.number }])));
      setStage("ready");
    } catch (e) {
      setError(errorText(e));
      setStage("start");
    }
  }, []);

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

  return { stage, categories, found, chosen, choose, selection, progress, stopping, stop, results, error, setError, check, clean };
}

export type Cleanup = ReturnType<typeof useCleanup>;
