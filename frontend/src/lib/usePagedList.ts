import { useEffect, useReducer, useState } from "react";
import { PagedList, type Page } from "./pages";

/** Loads a long list in pages. A new list starts whenever `key` changes. */
export function usePagedList<T, P extends Page<T>>(
  key: string,
  load: (offset: number, limit: number) => Promise<P>,
): PagedList<T, P> | null {
  const [, redraw] = useReducer((n: number) => n + 1, 0);
  const [list, setList] = useState<PagedList<T, P> | null>(null);
  useEffect(() => {
    const next = new PagedList<T, P>(load, () => {
      // Show the new list only once it has something, so filters don't flicker.
      setList(next);
      redraw();
    });
    next.want(0, 0);
    return () => next.close();
    // `load` is a new function on every render; `key` says when it matters.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
  return list;
}
