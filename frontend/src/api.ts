// The only file that calls Go. It also turns Go's empty (null) lists into [].
import { Events } from "@wailsio/runtime";
import { CleanService, DeveloperService, HistoryService, RecycleService, ScanService, SettingsService, UpdateService } from "../bindings/laytzpc-cleaner/internal/app";
import type * as models from "../bindings/laytzpc-cleaner/internal/app/models";
import type { Page } from "./lib/pages";

export type { BackupRow, Category, CleanProgress, Drive, FileQuery, FileRow, FolderRow, Info, Item, ModuleRow, PathRow, ProjectFolder, RecycleFile, ScanProgress, ScanSummary, SkippedFolder, Tool, ToolResult, Updates } from "../bindings/laytzpc-cleaner/internal/app/models";

type Lists<T, K extends keyof T> = Omit<T, K> & { [P in K]: NonNullable<T[P]> };
export type Found = Lists<models.Found, "notes" | "bins">;
export type Preview = { number: number; found: Found[] };
export type CleanResults = Lists<models.Results, "reports">;
export type RecyclePlan = Lists<models.RecyclePlan, "files">;
export type RecycleResults = Lists<models.RecycleResults, "skipped">;
export type PastCleanup = Lists<models.PastCleanup, "parts">;
export type History = { cleanups: PastCleanup[]; unread: number };
export type Finds = Lists<models.Finds, "modules" | "backups">;
export type ToolList = Lists<models.ToolList, "tools" | "docker">;
export type Preferences = Lists<models.Preferences, "excludes">;

function result<T>(value: T | null): T {
  if (value === null) throw new Error("The app didn't answer. Try again.");
  return value;
}

function preview(value: models.Preview | null): Preview {
  const p = result(value);
  return { number: p.number, found: (p.found ?? []).map((f) => ({ ...f, notes: f.notes ?? [], bins: f.bins ?? [] })) };
}

function recyclePlan(value: models.RecyclePlan | null): RecyclePlan {
  const p = result(value);
  return { ...p, files: p.files ?? [] };
}

const preferences = (p: models.Preferences): Preferences => ({ ...p, excludes: p.excludes ?? [] });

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
  categories: async () => (await CleanService.Categories()) ?? [],
  check: async (drive: string) => preview(await CleanService.Check(drive)),
  checkAdmin: async () => preview(await CleanService.CheckAdmin()),
  endAdmin: () => CleanService.EndAdmin(),
  previewFiles: async (preview: number, category: string, offset: number, limit: number) =>
    page(await CleanService.Files(preview, category, offset, limit)),
  clean: async (preview: number, categories: string[], emptyBin: boolean): Promise<CleanResults> => {
    const r = result(await CleanService.Clean(preview, categories, emptyBin));
    return { ...r, reports: r.reports ?? [] };
  },
  cleanSkipped: async (preview: number, category: string, offset: number, limit: number) =>
    page(await CleanService.Skipped(preview, category, offset, limit)),
  cancelClean: () => CleanService.Cancel(),
  prepareRecycle: async (scan: number, ids: number[]) => recyclePlan(await RecycleService.Prepare(scan, ids)),
  recycle: async (plan: number): Promise<RecycleResults> => {
    const r = result(await RecycleService.Move(plan));
    return { ...r, skipped: r.skipped ?? [] };
  },
  projectFolders: async () => (await DeveloperService.Folders()) ?? [],
  pickProjectFolder: async () => (await DeveloperService.Pick()) ?? [],
  unpickProjectFolder: async (path: string) => (await DeveloperService.Unpick(path)) ?? [],
  findProjects: async (): Promise<Finds> => {
    const f = result(await DeveloperService.Find());
    return { ...f, modules: f.modules ?? [], backups: f.backups ?? [] };
  },
  previewModules: async (finds: number, ids: number[]) => preview(await DeveloperService.PreviewModules(finds, ids)),
  prepareBackups: async (finds: number, ids: number[]) => recyclePlan(await DeveloperService.PrepareBackups(finds, ids)),
  tools: async (): Promise<ToolList> => {
    const t = result(await DeveloperService.Tools());
    return { tools: t.tools ?? [], docker: t.docker ?? [] };
  },
  runTool: async (id: string) => result(await DeveloperService.RunTool(id)),
  history: async (): Promise<History> => {
    const h = result(await HistoryService.Load());
    return { unread: h.unread, cleanups: (h.cleanups ?? []).map((c) => ({ ...c, parts: c.parts ?? [] })) };
  },
  historyLines: async (cleanup: string, skipped: boolean, offset: number, limit: number) =>
    page(await HistoryService.Lines(cleanup, skipped, offset, limit)),
  welcome: async () => preferences(await SettingsService.Welcome()),
  preferences: async () => preferences(await SettingsService.Load()),
  exclude: async (folder: boolean) => preferences(await SettingsService.Exclude(folder)),
  include: async (path: string) => preferences(await SettingsService.Include(path)),
  resetPreferences: async () => preferences(await SettingsService.Reset()),
  updates: () => UpdateService.State(),
  turnUpdates: (on: boolean) => UpdateService.Turn(on),
  checkForUpdate: () => UpdateService.Check(),
  installUpdate: () => UpdateService.Install(),
  openReleases: () => UpdateService.OpenPage(),
  onCleanProgress: (fn: (progress: models.CleanProgress) => void) => Events.On("clean:progress", (e) => fn(e.data as models.CleanProgress)),
  onAdminEnded: (fn: () => void) => Events.On("clean:admin-ended", () => fn()),
  onScanProgress: (fn: (progress: models.ScanProgress) => void) => Events.On("scan:progress", (e) => fn(e.data as models.ScanProgress)),
  onScanFinished: (fn: (finished: models.ScanFinished) => void) => Events.On("scan:finished", (e) => fn(e.data as models.ScanFinished)),
};
