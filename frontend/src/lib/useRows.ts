import { defaultRangeExtractor, useVirtualizer, type Range } from "@tanstack/react-virtual";
import { useCallback, useEffect, useRef, useState, type KeyboardEvent } from "react";

/**
 * A long list where only the visible rows exist, usable with the keyboard. Tab
 * goes to one row, the arrow keys go to other rows, and left and right go
 * through the controls in a row. Those need a data-control name.
 */
export function useRows(count: number, height: number) {
  const scroller = useRef<HTMLDivElement>(null);
  const [wanted, setWanted] = useState(0);
  const active = Math.min(wanted, Math.max(count - 1, 0));
  const focusNext = useRef<string | null>(null); // the control to focus after a move, or "" for the row

  // The active row always exists. Otherwise the focus would be lost as soon as
  // the user scrolls away from it.
  const rangeExtractor = useCallback((range: Range) => {
    const list = defaultRangeExtractor(range);
    return active < range.count && !list.includes(active) ? [...list, active].sort((a, b) => a - b) : list;
  }, [active]);
  const rows = useVirtualizer({ count, getScrollElement: () => scroller.current, estimateSize: () => height, overscan: 12, rangeExtractor });

  useEffect(() => {
    if (focusNext.current === null) return;
    const row = scroller.current?.querySelector<HTMLElement>(`[data-row="${active}"]`);
    if (!row) return;
    const control = focusNext.current && row.querySelector<HTMLElement>(`[data-control="${focusNext.current}"]:not(:disabled)`);
    (control || row).focus({ preventScroll: true });
    focusNext.current = null;
  });

  const move = (to: number) => {
    const index = Math.max(0, Math.min(to, count - 1));
    focusNext.current = document.activeElement?.getAttribute("data-control") ?? "";
    setWanted(index);
    rows.scrollToIndex(index);
  };

  const onKeyDown = (e: KeyboardEvent) => {
    const page = Math.max(1, Math.floor((scroller.current?.clientHeight ?? 0) / height) - 1);
    const steps: Record<string, number> = { ArrowDown: active + 1, ArrowUp: active - 1, PageDown: active + page, PageUp: active - page, Home: 0, End: count - 1 };
    const to = steps[e.key];
    if (to !== undefined) {
      e.preventDefault();
      move(to);
    } else if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
      const row = (e.target as HTMLElement).closest<HTMLElement>("[data-row]");
      if (!row) return;
      e.preventDefault();
      const stops = [row, ...row.querySelectorAll<HTMLElement>("[data-control]:not(:disabled)")];
      stops[stops.indexOf(e.target as HTMLElement) + (e.key === "ArrowRight" ? 1 : -1)]?.focus();
    }
  };

  const rowProps = (index: number) => ({ "data-row": index, tabIndex: index === active ? 0 : -1, onFocus: () => setWanted(index) });
  const reset = () => setWanted(0);
  const from = rows.range?.startIndex ?? 0;
  const to = rows.range?.endIndex ?? 0;
  return { scroller, rows, from, to, active, move, reset, onKeyDown, rowProps };
}
