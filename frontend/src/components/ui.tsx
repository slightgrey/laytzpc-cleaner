import { useId, useLayoutEffect, useRef, type ButtonHTMLAttributes, type ComponentProps, type ReactNode, type SelectHTMLAttributes } from "react";

type Look = "primary" | "plain" | "danger";

const looks: Record<Look, string> = {
  primary: "bg-accent text-accent-ink hover:brightness-110 disabled:hover:brightness-100",
  plain: "border border-line bg-surface text-ink hover:bg-raised",
  danger: "bg-danger text-accent-ink hover:brightness-110",
};

export function Button({ look = "plain", className = "", ...rest }: ComponentProps<"button"> & { look?: Look }) {
  return (
    <button
      type="button"
      className={`inline-flex h-9 shrink-0 items-center justify-center gap-2 rounded-md px-4 font-medium disabled:cursor-not-allowed disabled:opacity-55 ${looks[look]} ${className}`}
      {...rest}
    />
  );
}

export function IconButton({ label, icon, ...rest }: { label: string; icon: ReactNode } & ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      className="inline-flex size-7 items-center justify-center rounded text-quiet hover:bg-accent-soft hover:text-accent disabled:cursor-not-allowed disabled:opacity-40 disabled:hover:bg-transparent"
      {...rest}
    >
      {icon}
    </button>
  );
}

export function Select({ label, options, ...rest }: { label: string; options: [value: string, text: string][] } & SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <label className="flex flex-col gap-1 text-xs text-quiet">
      {label}
      <select className="h-9 rounded-md border border-line bg-surface px-2 text-sm text-ink" {...rest}>
        {options.map(([value, text]) => (
          <option key={value} value={value}>
            {text}
          </option>
        ))}
      </select>
    </label>
  );
}

const tones = {
  info: "border-line bg-surface text-ink",
  warn: "border-warn/30 bg-warn-soft text-warn",
  danger: "border-danger/30 bg-danger-soft text-danger",
};

export function Notice({ tone = "info", children, action }: { tone?: keyof typeof tones; children: ReactNode; action?: ReactNode }) {
  return (
    <div role={tone === "danger" ? "alert" : "status"} className={`flex items-center justify-between gap-4 rounded-md border px-4 py-2.5 ${tones[tone]}`}>
      <div className="selectable">{children}</div>
      {action}
    </div>
  );
}

export function Heading({ title, children, aside }: { title: string; children?: ReactNode; aside?: ReactNode }) {
  return (
    <header className="flex items-end justify-between gap-6">
      <div>
        <h1 className="font-display text-2xl font-semibold tracking-tight">{title}</h1>
        {children && <p className="mt-1 max-w-[70ch] break-words text-quiet">{children}</p>}
      </div>
      {aside}
    </header>
  );
}

/** A size bar. The size is always written next to it, so color never carries the meaning alone. */
export function Bar({ part, whole }: { part: number; whole: number }) {
  const percent = whole > 0 ? Math.min(100, (part / whole) * 100) : 0;
  return (
    <div aria-hidden className="h-1.5 w-full overflow-hidden rounded-full bg-line">
      <div className="h-full rounded-full bg-accent" style={{ width: `${percent}%` }} />
    </div>
  );
}

/** The only two labels a category can have. */
export function Label({ safe }: { safe: boolean }) {
  return (
    <span className={`shrink-0 rounded px-2 py-0.5 text-xs font-semibold ${safe ? "bg-accent-soft text-accent" : "bg-warn-soft text-warn"}`}>
      {safe ? "Safe" : "Review first"}
    </span>
  );
}

/** A question that must be answered first. Escape means Cancel. */
export function Dialog({ title, children, actions, onCancel }: { title: string; children: ReactNode; actions: ReactNode; onCancel: () => void }) {
  const ref = useRef<HTMLDialogElement>(null);
  const cancel = useRef<HTMLButtonElement>(null);
  const id = useId();
  // A layout effect closes the dialog while it is still on the page. Only then
  // does the keyboard focus go back to the button that opened it.
  useLayoutEffect(() => {
    const dialog = ref.current;
    dialog?.showModal();
    cancel.current?.focus();
    return () => dialog?.close();
  }, []);
  return (
    <dialog ref={ref} aria-labelledby={id} onCancel={(e) => { e.preventDefault(); onCancel(); }} className="m-auto w-[34rem] max-w-[90vw] rounded-xl border border-line bg-surface p-6 text-ink shadow-xl backdrop:bg-black/50">
      <h2 id={id} className="font-display text-lg font-semibold">{title}</h2>
      <div className="mt-3 flex flex-col gap-3">{children}</div>
      <div className="mt-6 flex justify-end gap-2">
        <Button ref={cancel} onClick={onCancel}>Cancel</Button>
        {actions}
      </div>
    </dialog>
  );
}
