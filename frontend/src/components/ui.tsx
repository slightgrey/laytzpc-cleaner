import type { ButtonHTMLAttributes, ReactNode, SelectHTMLAttributes } from "react";

type Look = "primary" | "plain" | "danger";

const looks: Record<Look, string> = {
  primary: "bg-accent text-accent-ink hover:brightness-110 disabled:hover:brightness-100",
  plain: "border border-line bg-surface text-ink hover:bg-raised",
  danger: "bg-danger text-accent-ink hover:brightness-110",
};

export function Button({ look = "plain", className = "", ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { look?: Look }) {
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
        {children && <p className="mt-1 max-w-[70ch] text-quiet">{children}</p>}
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
