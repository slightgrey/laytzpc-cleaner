import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { api, type Info, type ScanProgress, type ScanSummary } from "./api";
import { icons } from "./components/icons";
import { Button, Notice } from "./components/ui";
import { driveOf, errorText } from "./lib/format";
import { useCleanup } from "./lib/useCleanup";
import { useDeveloper } from "./lib/useDeveloper";
import { useUpdates } from "./lib/useUpdates";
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
type View = { screen: Screen; drive: string }; // the drive is "" for screens that aren't about one

export default function App() {
  const [info, setInfo] = useState<Info | null>(null);
  const [{ screen, drive }, setView] = useState<View>({ screen: "home", drive: "" });
  const atHome = useRef(true);
  atHome.current = screen === "home";
  const [scanning, setScanning] = useState<string | null>(null);
  const [cancelling, setCancelling] = useState(false);
  const [progress, setProgress] = useState<ScanProgress | null>(null);
  const [scans, setScans] = useState<ReadonlyMap<string, ScanSummary>>(new Map()); // the finished scan of each drive
  const [cleanupDrive, setCleanupDrive] = useState("");
  const [openDrive, setOpenDrive] = useState(""); // the one drive whose menu is open
  const [error, setError] = useState("");
  const [query, setQuery] = useState(defaultQuery);
  const [revision, setRevision] = useState(0); // goes up when files leave the results
  const windowsDrive = driveOf(info?.windowsDrive ?? "C:");
  const summary = scans.get(drive);
  const cleanup = useCleanup(cleanupDrive || windowsDrive);
  const developer = useDeveloper();
  const updates = useUpdates();
  const [welcomed, setWelcomed] = useState<boolean | null>(null); // null until the settings are read
  const main = useRef<HTMLElement>(null);
  const replaced = (stage: string) => (["preview", "cleaning", "done"].includes(stage) ? stage : "");
  useNewView(`${screen} ${drive} ${replaced(cleanup.stage)} ${replaced(developer.stage)}`);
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
      const { summary } = finished;
      if (!summary) return;
      const scanned = driveOf(summary.root);
      setScans((old) => new Map(old).set(scanned, summary));
      // Someone who is busy elsewhere finds the drive in the menu.
      if (!atHome.current) return;
      setView({ screen: "files", drive: scanned });
      setOpenDrive(scanned);
    });
    return () => {
      offProgress();
      offFinished();
    };
  }, []);

  const scan = useCallback(async (path: string) => {
    setError("");
    setProgress(null);
    setScanning(path);
    const scanned = driveOf(path);
    setScans((old) => new Map([...old].filter(([d]) => d !== scanned)));
    setView((v) => (v.drive === scanned && v.screen !== "cleanup" ? { screen: "home", drive: "" } : v));
    try {
      await api.startScan(path);
    } catch (e) {
      setScanning(null);
      setError(errorText(e));
    }
  }, []);

  const go = (to: Screen, on = "") => {
    if (to === "cleanup") setCleanupDrive(on);
    if (on) setOpenDrive(on); // which closes the others
    setView({ screen: to, drive: on });
    main.current?.focus();
  };

  // Only one drive can be cleaned at a time.
  const cleaning = cleanup.stage === "checking" || cleanup.stage === "cleaning" ? cleanup.drive : "";

  if (welcomed === null || !info) return null;
  if (!welcomed) return <Welcome name={info.name} onDone={() => { setWelcomed(true); void api.welcome().catch(() => {}); }} />;
  return (
    <div className="grid h-full grid-cols-[208px_minmax(0,1fr)] grid-rows-[minmax(0,1fr)]">
      <nav aria-label="Main" className="flex flex-col gap-1 overflow-y-auto border-r border-line bg-surface p-3">
        <p className="px-3 pt-2 pb-4 font-display text-base font-semibold">{info.name}</p>
        <NavItem icon={icons.home} on={screen === "home"} onClick={() => go("home")}>Home</NavItem>
        {scans.size > 0 && (
          <NavGroup title="Scanned drives">
            {[...scans].sort(([a], [b]) => a.localeCompare(b)).map(([d, scan]) => (
              <DriveMenu key={d} drive={d} open={openDrive === d} inside={drive === d} detail={scan.incomplete ? "Incomplete scan" : scan.root.length > 3 ? `Only ${scan.root}` : ""} onToggle={() => (openDrive === d ? setOpenDrive("") : go("files", d))}>
                <NavItem icon={icons.files} on={screen === "files" && drive === d} onClick={() => go("files", d)}>Big files</NavItem>
                <NavItem icon={icons.folders} on={screen === "folders" && drive === d} onClick={() => go("folders", d)}>Folders</NavItem>
                <NavItem icon={icons.clean} on={screen === "cleanup" && drive === d} disabled={cleaning !== "" && cleaning !== d} title={cleaning && cleaning !== d ? `Wait until drive ${cleaning} is done.` : undefined} onClick={() => go("cleanup", d)}>Clean up</NavItem>
              </DriveMenu>
            ))}
          </NavGroup>
        )}
        <NavGroup title="All drives">
          <NavItem icon={icons.developer} on={screen === "developer"} onClick={() => go("developer")}>Developer</NavItem>
          <NavItem icon={icons.history} on={screen === "history"} onClick={() => go("history")}>History</NavItem>
          <NavItem icon={icons.settings} on={screen === "settings"} onClick={() => go("settings")}>Settings</NavItem>
        </NavGroup>
        {updates.state?.found && screen !== "settings" && (
          <div role="status" className="mt-auto pt-4">
            <button type="button" onClick={() => go("settings")} className="w-full rounded-md border border-line bg-raised px-3 py-2 text-left text-xs hover:bg-accent-soft">
              Version {updates.state.found} is available. <span className="font-semibold text-accent">See Settings</span>
            </button>
          </div>
        )}
      </nav>
      <main ref={main} tabIndex={-1} className="flex min-h-0 flex-col outline-none">
        {scanning && (
          <Scanning path={scanning} progress={progress} cancelling={cancelling} onCancel={() => { setCancelling(true); void api.cancelScan(); }} />
        )}
        {(error || (summary?.incomplete && screen !== "cleanup")) && (
          <div className="flex flex-col gap-2 px-8 pt-6">
            {error && <Notice tone="danger" action={<Button onClick={() => setError("")}>Close</Button>}>{error}</Notice>}
            {summary?.incomplete && screen !== "cleanup" && (
              <Notice tone="warn" action={<Button onClick={() => scan(summary.root)}>Scan again</Button>}>
                <strong>Incomplete scan.</strong> It was cancelled, so totals only include what was found up to then.
              </Notice>
            )}
          </div>
        )}
        <div id="content" className="min-h-0 flex-1 overflow-y-auto">
          {screen === "files" && summary ? (
            <BigFiles key={summary.scan} summary={summary} revision={revision} query={query} onQuery={setQuery} onMoved={(next) => { setScans((old) => new Map(old).set(drive, next)); setRevision(revision + 1); }} />
          ) : screen === "folders" && summary ? (
            <Folders key={`${summary.scan} ${revision}`} summary={summary} />
          ) : screen === "skipped" && summary ? (
            <Skipped summary={summary} onBack={() => go("home")} />
          ) : screen === "cleanup" ? (
            <CleanUp key={drive} cleanup={cleanup} windowsDrive={windowsDrive} />
          ) : screen === "developer" ? (
            <Developer developer={developer} />
          ) : screen === "history" ? (
            <History />
          ) : screen === "settings" ? (
            <Settings version={info.version} updates={updates} />
          ) : (
<Home scans={scans} scanning={scanning !== null} cleaning={cleaning} onScan={scan} onCleanUp={(d) => go("cleanup", d)} onSkipped={(d) => go("skipped", d)} />
          )}
        </div>
      </main>
    </div>
  );
}

interface DriveMenuProps {
  drive: string;
  open: boolean;
  inside: boolean; // the screen on show is about this drive
  detail: string;
  onToggle: () => void;
  children: ReactNode;
}

/** A drive letter that opens to its own screens. */
function DriveMenu({ drive, open, inside, detail, onToggle, children }: DriveMenuProps) {
  return (
    <div role="group" aria-label={`Drive ${drive}`} className="flex flex-col gap-1">
      <button type="button" aria-expanded={open} onClick={onToggle} className={`flex h-9 shrink-0 items-center gap-3 rounded-md px-3 text-left font-semibold hover:bg-raised ${inside ? "text-accent" : ""}`}>
        {icons.drive}
        <span className="flex-1">Drive {drive}</span>
        {open ? icons.open : icons.closed}
      </button>
      {open && (
        <div className="ml-5 flex flex-col gap-1 border-l border-line pl-2">
          {detail && <p className="truncate px-3 text-xs text-quiet" title={detail}>{detail}</p>}
          {children}
        </div>
      )}
    </div>
  );
}

function NavGroup({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div role="group" aria-label={title} className="mt-4 flex flex-col gap-1">
      <p aria-hidden className="px-3 pb-1 text-xs font-semibold text-quiet">{title}</p>
      {children}
    </div>
  );
}

function NavItem({ icon, on, children, ...rest }: { icon: ReactNode; on: boolean; disabled?: boolean; title?: string; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-current={on ? "page" : undefined}
      className={`flex h-9 shrink-0 items-center gap-3 rounded-md px-3 text-left font-medium disabled:cursor-not-allowed disabled:text-quiet disabled:opacity-60 ${on ? "bg-accent-soft text-accent shadow-[inset_3px_0_0_var(--accent)]" : "enabled:hover:bg-raised"}`}
      {...rest}
    >
      {icon}
      {children}
    </button>
  );
}
