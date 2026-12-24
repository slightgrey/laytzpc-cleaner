import { useEffect, useRef } from "react";

const main = () => document.querySelector("main");

/** When the focused button disappears, such as after "Clear selection",
 * keyboard users would start again at the top of the window. This continues at
 * the content instead. */
export function useKeptFocus(when: string | number | boolean) {
  useEffect(() => {
    if (document.activeElement === document.body) main()?.focus();
  }, [when]);
}

/** Starts at the top when another view replaces the content. */
export function useNewView(view: string) {
  const last = useRef(view);
  useKeptFocus(view);
  useEffect(() => {
    if (last.current !== view) document.getElementById("content")?.scrollTo({ top: 0 });
    last.current = view;
  }, [view]);
}
