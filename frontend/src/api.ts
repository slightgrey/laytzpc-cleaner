// The only file that calls Go. It also turns Go's empty (null) lists into [].
import { Events } from "@wailsio/runtime";
import { ScanService } from "../bindings/laytzpc-cleaner/internal/app";
import type * as models from "../bindings/laytzpc-cleaner/internal/app/models";
import type { Page } from "./lib/pages";

export type { Drive, FileQuery, FileRow, FolderRow, Info, Item, ScanProgress, ScanSummary, SkippedFolder } from "../bindings/laytzpc-cleaner/internal/app/models";

export interface FilePage extends Page<models.FileRow> {
  sizeOnDisk: number;
}

function page<T>(result: { rows: T[] | null; total: number } | null): Page<T> {
  return { rows: result?.rows ?? [], total: result?.total ?? 0 };
}

export const api = {
  info: () => ScanService.Info(),
  drives: async () => (await ScanService.Drives()) ?? [],
  chooseFolder: () => ScanService.ChooseFolder(),
  startScan: (path: string) => ScanService.StartScan(path),
  cancelScan: () => ScanService.CancelScan(),
  files: async (scan: number, query: models.FileQuery, offset: number, limit: number): Promise<FilePage> => {
    const result = await ScanService.Files(scan, query, offset, limit);
    return { ...page(result), sizeOnDisk: result?.sizeOnDisk ?? 0 };
  },
  subfolders: async (scan: number, folder: number, offset: number, limit: number) =>
    page(await ScanService.Subfolders(scan, folder, offset, limit)),
  skippedFolders: async (scan: number) => (await ScanService.SkippedFolders(scan)) ?? [],
  showInExplorer: (item: models.Item) => ScanService.ShowInExplorer(item),
  copyPath: (item: models.Item) => ScanService.CopyPath(item),
  onScanProgress: (fn: (progress: models.ScanProgress) => void) => Events.On("scan:progress", (e) => fn(e.data as models.ScanProgress)),
  onScanFinished: (fn: (finished: models.ScanFinished) => void) => Events.On("scan:finished", (e) => fn(e.data as models.ScanFinished)),
};
