import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { api, type Info, type ScanProgress, type ScanSummary } from "./api";
import { icons } from "./components/icons";
import { Button, Notice } from "./components/ui";
import { errorText, formatCount, formatDuration, formatSize } from "./lib/format";
import { useCleanup } from "./lib/useCleanup";
import { useDeveloper } from "./lib/useDeveloper";
import { useKeptFocus, useNewView } from "./lib/view";
import { BigFiles, defaultQuery } from "./screens/BigFiles";
import { CleanUp } from "./screens/CleanUp";
import { Developer } from "./screens/Developer";
import { Folders } from "./screens/Folders";
import { History } from "./screens/History";
import { Home } from "./screens/Home";
import { Scanning } from "./screens/Scanning";
import { Settings } from "./screens/Settings";
import { Skipped } from "./screens/Skipped";
import { Welcome } from "./screens/Welcome";

type Screen = "home" | "files" | "folders" | "skipped" | "cleanup" | "developer" | "history" | "settings";

export default function App() {
  const [info, setInfo] = useState<Info | null>(null);
  const [screen, setScreen] = useState<Screen>("home");
  const [scanning, setScanning] = useState<string | null>(null);
  const [cancelling, setCancelling] = useState(false);
  const [progress, setProgress] = useState<ScanProgress | null>(null);
  const [summary, setSummary] = useState<ScanSummary | null>(null);
  const [error, setError] = useState("");
  const [query, setQuery] = useState(defaultQuery);
  const [revision, setRevision] = useState(0); // goes up when files leave the results
  const cleanup = useCleanup();
  const developer = useDeveloper();
  const [welcomed, setWelcomed] = useState<boolean | null>(null); // null until the settings are read
  const main = useRef<HTMLElement>(null);
  const replaced = (stage: string) => (["preview", "cleaning", "done"].includes(stage) ? stage : "");
  useNewView(`${screen} ${replaced(cleanup.stage)} ${replaced(developer.stage)}`);
  useKeptFocus(`${welcomed} ${scanning} ${error} ${cleanup.stage} ${developer.stage} ${developer.running}`);

  useEffect(() => {
    void api.info().then((i) => {
      setInfo(i);
      document.title = i.name;
    });
    void api.preferences().then((p) => setWelcomed(p.welcomed), () => setWelcomed(true));
    const offProgress = api.onScanProgress(setProgress);
    const offFinished = api.onScanFinished((finished) => {
      setScanning(null);
      setCancelling(false);
      if (finished.error) setError(finished.error);
      setSummary(finished.summary ?? null);
      if (finished.summary) setScreen("files");
    });
    return () => {
      offProgress();
      offFinished();
    };
  }, []);

  const scan = useCallback(async (path: string) => {
    setError("");
    setProgress(null);
    setSummary(null);
    setScanning(path);
    try {
      await api.startScan(path);
    } catch (e) {
      setScanning(null);
      setError(errorText(e));
    }
  }, []);

  const go = (to: Screen) => {
    setScreen(to);
    main.current?.focus();
  };

  if (welcomed === null) return null;
  if (!welcomed) return <Welcome name={info?.name ?? ""} onDone={() => { setWelcomed(true); void api.welcome().catch(() => {}); }} />;
  return (
    <div className="grid h-full grid-cols-[208px_minmax(0,1fr)]">
      <nav aria-label="Main" className="flex flex-col gap-1 border-r border-line bg-surface p-3">
        <p className="px-3 pt-2 pb-4 font-display text-base font-semibold">{info?.name}</p>
        <NavItem icon={icons.home} on={screen === "home"} onClick={() => go("home")}>Home</NavItem>
        <NavItem icon={icons.files} on={screen === "files"} disabled={!summary} onClick={() => go("files")}>Big files</NavItem>
        <NavItem icon={icons.folders} on={screen === "folders"} disabled={!summary} onClick={() => go("folders")}>Folders</NavItem>
        <NavItem icon={icons.clean} on={screen === "cleanup"} onClick={() => go("cleanup")}>Clean up</NavItem>
        <NavItem icon={icons.developer} on={screen === "developer"} onClick={() => go("developer")}>Developer</NavItem>
        <NavItem icon={icons.history} on={screen === "history"} onClick={() => go("history")}>History</NavItem>
        <NavItem icon={icons.settings} on={screen === "settings"} onClick={() => go("settings")}>Settings</NavItem>
        {summary && (
          <section aria-label="Last scan" className="mt-auto flex flex-col gap-0.5 px-3 pb-2 text-xs text-quiet">
            <p className="truncate font-semibold text-ink" title={summary.root}>{summary.root}</p>
            <p>{formatCount(summary.files, "file")}</p>
            <p>{formatSize(summary.sizeOnDisk)} on disk</p>
            <p>Scanned in {formatDuration(summary.seconds)}</p>
            {summary.skipped > 0 && (
              <button type="button" className="w-fit rounded text-left font-medium text-accent hover:underline" onClick={() => go("skipped")}>
                {formatCount(summary.skipped, "folder")} not read
              </button>
            )}
          </section>
        )}
      </nav>
      <main ref={main} tabIndex={-1} className="flex min-h-0 flex-col outline-none">
        {scanning && (
          <Scanning path={scanning} progress={progress} cancelling={cancelling} onCancel={() => { setCancelling(true); void api.cancelScan(); }} />
        )}
        {(error || summary?.incomplete) && (
          <div className="flex flex-col gap-2 px-8 pt-6">
            {error && <Notice tone="danger" action={<Button onClick={() => setError("")}>Close</Button>}>{error}</Notice>}
            {summary?.incomplete && (
              <Notice tone="warn" action={<Button onClick={() => scan(summary.root)}>Scan again</Button>}>
                <strong>Incomplete scan.</strong> It was cancelled, so totals only include what was found up to then.
              </Notice>
            )}
          </div>
        )}
        <div id="content" className="min-h-0 flex-1 overflow-y-auto">
          {screen === "files" && summary ? (
            <BigFiles key={summary.scan} summary={summary} revision={revision} query={query} onQuery={setQuery} onMoved={(next) => { setSummary(next); setRevision(revision + 1); }} />
          ) : screen === "folders" && summary ? (
            <Folders key={`${summary.scan} ${revision}`} summary={summary} />
          ) : screen === "skipped" && summary ? (
            <Skipped summary={summary} />
          ) : screen === "cleanup" ? (
            <CleanUp cleanup={cleanup} />
          ) : screen === "developer" ? (
            <Developer developer={developer} />
          ) : screen === "history" ? (
            <History />
          ) : screen === "settings" ? (
            <Settings />
          ) : (
            <Home busy={scanning !== null} onScan={scan} onCleanUp={() => go("cleanup")} />
          )}
        </div>
      </main>
    </div>
  );
}

function NavItem({ icon, on, children, ...rest }: { icon: ReactNode; on: boolean; disabled?: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-current={on ? "page" : undefined}
      className={`flex h-9 items-center gap-3 rounded-md px-3 text-left font-medium disabled:cursor-not-allowed disabled:text-quiet disabled:opacity-60 ${on ? "bg-accent-soft text-accent shadow-[inset_3px_0_0_var(--accent)]" : "enabled:hover:bg-raised"}`}
      {...rest}
    >
      {icon}
      {children}
    </button>
  );
}
