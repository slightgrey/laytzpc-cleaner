import type { ReactNode } from "react";

function Icon({ children }: { children: ReactNode }) {
  return (
    <svg viewBox="0 0 20 20" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      {children}
    </svg>
  );
}

export const icons = {
  home: <Icon><path d="M3 9.5 10 3.5l7 6M5 8.5V16h10V8.5" /></Icon>,
  drive: <Icon><path d="M3 11.5 5 4.5h10l2 7v4H3zM3 11.5h14M13.5 13.5h.5" /></Icon>,
  files: <Icon><path d="M5 2.5h6.5L15.5 6.5v11H5zM11 2.5V7h4.5" /></Icon>,
  folders: <Icon><path d="M2.5 5h5l1.5 2h8.5v8.5h-15z" /></Icon>,
  clean: <Icon><path d="M4 6h12M8 6V3.5h4V6M5.5 6l.8 11h7.4l.8-11M8.5 9v5M11.5 9v5" /></Icon>,
  developer: <Icon><path d="m6.5 6-4 4 4 4M13.5 6l4 4-4 4M11.5 4l-3 12" /></Icon>,
  history: <Icon><path d="M3.5 10a6.5 6.5 0 1 0 2-4.7L3.5 7M3.5 3.5V7H7M10 6.5V10l2.5 1.5" /></Icon>,
  settings: <Icon><path d="M3 6h7M14 6h3M3 14h3M10 14h7" /><circle cx="12" cy="6" r="2" /><circle cx="8" cy="14" r="2" /></Icon>,
  show: <Icon><path d="M8 4.5H3.5v12h12V12M11.5 3.5h5v5M16 4l-7 7" /></Icon>,
  copy: <Icon><path d="M7 7h9.5v9.5H7zM13 7V3.5H3.5V13H7" /></Icon>,
  closed: <Icon><path d="m8 5.5 4.5 4.5L8 14.5" /></Icon>,
  open: <Icon><path d="M5.5 8 10 12.5 14.5 8" /></Icon>,
};
