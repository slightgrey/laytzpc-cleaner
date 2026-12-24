import type { Category, CleanResults, Found } from "../api";

export const recycleBin = "recycle-bin";

/** What was found for a category, with the number of the preview that lists it. */
export type Finding = Found & { preview: number };

export interface Selection {
  categories: Category[];
  files: number;
  size: number;
  bin?: Finding; // the Recycle Bin is confirmed separately
}

/** Adds up the chosen categories that have something to clean. */
export function select(categories: Category[], found: ReadonlyMap<string, Finding>, chosen: ReadonlySet<string>): Selection {
  const selection: Selection = { categories: [], files: 0, size: 0 };
  for (const category of categories) {
    const finding = found.get(category.id);
    if (!chosen.has(category.id) || !finding || finding.files === 0) continue;
    selection.categories.push(category);
    if (category.id === recycleBin) {
      selection.bin = finding;
      continue;
    }
    selection.files += finding.files;
    selection.size += finding.size;
  }
  return selection;
}

/** Combines the results of several cleanups into one. */
export function combine(all: CleanResults[]): Omit<CleanResults, "number" | "reports"> & { reports: (CleanResults["reports"][number] & { preview: number })[] } {
  return {
    freed: all.reduce((sum, r) => sum + r.freed, 0),
    cancelled: all.some((r) => r.cancelled),
    problem: all.map((r) => r.problem).filter(Boolean).join(" "),
    reports: all.flatMap((r) => r.reports.map((report) => ({ ...report, preview: r.number }))),
  };
}
