import { describe, expect, it } from "vitest";
import type { Category } from "../api";
import { combine, recycleBin, select, type Finding } from "./cleanup";

const category = (id: string): Category => ({ id, name: id, description: "", safe: true, defaultEnabled: true, admin: false });
const finding = (id: string, files: number, size: number): [string, Finding] => [id, { category: id, files, size, notes: [], bins: [], here: true, preview: 1 }];

describe("select", () => {
  const categories = ["temp", "caches", "empty", recycleBin].map(category);
  const found = new Map([finding("temp", 2, 100), finding("caches", 3, 50), finding("empty", 0, 0), finding(recycleBin, 7, 900)]);

  it("adds up chosen categories and keeps the Recycle Bin apart", () => {
    const s = select(categories, found, new Set(["temp", "empty", recycleBin]));
    expect(s.categories.map((c) => c.id)).toEqual(["temp", recycleBin]);
    expect([s.files, s.size, s.bin?.size]).toEqual([2, 100, 900]);
  });

  it("selects nothing before a check", () => {
    expect(select(categories, new Map(), new Set(["temp"])).categories).toEqual([]);
  });
});

describe("combine", () => {
  it("adds up what was freed and remembers which preview each report is from", () => {
    const report = { category: "temp", removed: 1, freed: 10, skipped: 0 };
    const all = combine([
      { number: 1, freed: 10, cancelled: false, problem: "", reports: [report] },
      { number: 2, freed: 5, cancelled: true, problem: "Stopped.", reports: [{ ...report, category: "caches", freed: 5 }] },
    ]);
    expect(all.freed).toBe(15);
    expect(all.cancelled).toBe(true);
    expect(all.problem).toBe("Stopped.");
    expect(all.reports.map((r) => r.preview)).toEqual([1, 2]);
  });
});
