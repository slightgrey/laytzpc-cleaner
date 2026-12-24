const units = ["bytes", "KB", "MB", "GB", "TB"];

/** Formats a size the way Windows does, where 1 KB is 1,024 bytes. */
export function formatSize(bytes: number): string {
  let unit = 0;
  let value = bytes;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  if (unit === 0) return bytes === 1 ? "1 byte" : `${bytes} bytes`;
  // Avoid "1024 MB" when rounding up reaches the next unit.
  if (Math.round(value) === 1024 && unit < units.length - 1) {
    value = 1;
    unit++;
  }
  return `${value.toLocaleString("en-US", { maximumFractionDigits: value < 10 ? 2 : value < 100 ? 1 : 0 })} ${units[unit]}`;
}

export function formatCount(n: number, one: string, many = `${one}s`): string {
  return `${n.toLocaleString("en-US")} ${n === 1 ? one : many}`;
}

/** "C:" for any path on that drive. */
export const driveOf = (path: string): string => path.slice(0, 2).toUpperCase();

/** Says which folder was scanned, or nothing if it was a whole drive. */
export const scannedPart = (root: string): string => (root.length > 3 ? `Only the folder you scanned: ${root}` : "");

export function formatDate(ms: number): string {
  if (!ms) return "Unknown";
  return new Date(ms).toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" });
}

export function formatDateTime(ms: number): string {
  return new Date(ms).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}

export function formatDuration(seconds: number): string {
  if (seconds < 1) return "under a second";
  if (seconds < 60) return formatCount(Math.round(seconds), "second");
  const minutes = Math.floor(seconds / 60);
  const rest = Math.round(seconds % 60);
  return rest ? `${minutes} min ${rest} s` : `${minutes} min`;
}

/** True when a file's length is worth showing next to its size on disk. */
export function lengthDiffers(size: number, sizeOnDisk: number): boolean {
  const gap = Math.abs(size - sizeOnDisk);
  return gap > 1024 * 1024 && gap > size * 0.05;
}

export const kinds: Record<string, string> = {
  video: "Video",
  image: "Image",
  audio: "Audio",
  document: "Document",
  archive: "Archive",
  "disk-image": "Disk image",
  program: "Program",
  database: "Database",
  other: "Other",
};

/** Gets a readable message out of whatever a failed call throws. */
export function errorText(error: unknown): string {
  const message = error instanceof Error ? error.message : String(error);
  try {
    const parsed = JSON.parse(message);
    if (typeof parsed?.message === "string") return parsed.message;
  } catch {
    // Not JSON, so it is already plain text.
  }
  return message || "Something went wrong. Try again.";
}
