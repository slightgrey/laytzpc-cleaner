import { describe, expect, it, vi } from "vitest";
import { errorText, formatCount, formatDuration, formatSize, lengthDiffers } from "./format";
import { PagedList } from "./pages";
import type { FolderRow } from "../api";
import { flatten, parentOf, type Loaded } from "./tree";

const MB = 1024 * 1024;

describe("format", () => {
  it.each([
    [0, "0 bytes"],
    [1, "1 byte"],
    [1024, "1 KB"],
    [1.5 * MB, "1.5 MB"],
    [1024 * MB - 1, "1 GB"],
    [366 * 1024 * MB, "366 GB"],
  ])("formats %d bytes", (bytes, want) => expect(formatSize(bytes)).toBe(want));

  it("formats counts and times", () => {
    expect(formatCount(1, "file")).toBe("1 file");
    expect(formatCount(2517075, "file")).toBe("2,517,075 files");
    expect(formatDuration(0.2)).toBe("under a second");
    expect(formatDuration(95)).toBe("1 min 35 s");
  });

  it("only mentions the length when it differs noticeably", () => {
    expect(lengthDiffers(100 * MB, 100 * MB + 4096)).toBe(false);
    expect(lengthDiffers(100 * MB, 40 * MB)).toBe(true);
  });

  it("finds the message in an error", () => {
    expect(errorText(new Error("Plain"))).toBe("Plain");
    expect(errorText(new Error('{"message":"Inside","kind":"RuntimeError"}'))).toBe("Inside");
  });
});

describe("PagedList", () => {
  const source = (total: number) =>
    vi.fn(async (offset: number, limit: number) => ({
      total,
      rows: Array.from({ length: Math.min(limit, total - offset) }, (_, i) => offset + i),
    }));
  const settle = () => new Promise((resolve) => setTimeout(resolve));

  it("loads only the pages that are needed, once", async () => {
    const load = source(1000);
    const list = new PagedList(load, () => {}, 100);
    list.want(0, 0);
    await settle();
    expect(list.total).toBe(1000);
    list.want(250, 310);
    list.want(250, 310);
    await settle();
    expect(load.mock.calls.map(([offset]) => offset)).toEqual([0, 200, 300]);
    expect(list.row(305)).toBe(305);
    expect(list.row(500)).toBeUndefined();
  });

  it("forgets pages that are far away", async () => {
    const list = new PagedList(source(10000), () => {}, 100, 3);
    for (const at of [0, 1000, 2000, 3000, 4000]) {
      list.want(at, at);
      await settle();
    }
    expect(list.row(4000)).toBe(4000);
    expect(list.row(0)).toBeUndefined();
  });

  it("stays quiet after it is closed", async () => {
    const changed = vi.fn();
    const list = new PagedList(source(10), changed);
    list.want(0, 0);
    list.close();
    await settle();
    expect(changed).not.toHaveBeenCalled();
  });

  it("keeps the error and can try again", async () => {
    let fail = true;
    const list = new PagedList(async () => {
      if (fail) throw new Error("no");
      return { total: 1, rows: ["a"] };
    }, () => {});
    list.want(0, 0);
    await settle();
    expect(list.error).toBeInstanceOf(Error);
    fail = false;
    list.want(0, 0);
    await settle();
    expect(list.error).toBeNull();
    expect(list.row(0)).toBe("a");
  });
});

describe("folder tree", () => {
  const folder = (id: number, sizeOnDisk = 0) => ({ id, name: `f${id}`, sizeOnDisk, files: 0, subfolders: 1 });
  it("lists only open folders and offers the rest", () => {
    const loaded = new Map([
      [0, { rows: [folder(1, 50), folder(2, 10)], total: 5 }],
      [1, { rows: [folder(3, 20)], total: 1 }],
      [2, { rows: [folder(4)], total: 1 }],
    ]);
    const lines = flatten(folder(0, 60), loaded, new Set([0, 1]));
    expect(lines.map((l) => (l.kind === "folder" ? `${l.depth}:${l.folder.id}/${l.parentSize}` : `more ${l.left}`))).toEqual([
      "0:0/60", "1:1/60", "2:3/50", "1:2/60", "more 3",
    ]);
  });
});

describe("parentOf", () => {
  it("finds the folder that a line is in", () => {
    const folder = (id: number): FolderRow => ({ id, name: String(id), sizeOnDisk: 1, files: 1, subfolders: 1 });
    const loaded: Loaded = new Map([[0, { rows: [folder(1), folder(2)], total: 3 }], [1, { rows: [folder(3)], total: 1 }]]);
    const lines = flatten(folder(0), loaded, new Set([0, 1])); // 0, 1, 3, 2, "more"
    expect(lines.map((_, i) => parentOf(lines, i))).toEqual([0, 0, 1, 0, 0]);
  });
});
