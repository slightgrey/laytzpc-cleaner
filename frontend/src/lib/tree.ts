import type { FolderRow } from "../api";

export type Loaded = ReadonlyMap<number, { rows: FolderRow[]; total: number }>;

export type Line =
  | { kind: "folder"; folder: FolderRow; depth: number; parentSize: number }
  | { kind: "more"; parent: number; depth: number; shown: number; left: number };

/** Turns the open part of the folder tree into a flat list of lines. */
export function flatten(root: FolderRow, loaded: Loaded, open: ReadonlySet<number>): Line[] {
  const lines: Line[] = [];
  const add = (folder: FolderRow, depth: number, parentSize: number) => {
    lines.push({ kind: "folder", folder, depth, parentSize });
    const inside = open.has(folder.id) ? loaded.get(folder.id) : undefined;
    if (!inside) return;
    for (const child of inside.rows) add(child, depth + 1, folder.sizeOnDisk);
    const left = inside.total - inside.rows.length;
    if (left > 0) lines.push({ kind: "more", parent: folder.id, depth: depth + 1, shown: inside.rows.length, left });
  };
  add(root, 0, root.sizeOnDisk);
  return lines;
}

/** The line of the folder that a line is in, or the line itself at the top. */
export function parentOf(lines: Line[], index: number): number {
  const depth = lines[index]?.depth ?? 0;
  for (let i = index - 1; i >= 0; i--) if (lines[i]!.depth < depth) return i;
  return index;
}
