import { useEffect, useState, type ReactNode } from "react";
import { api, type ModuleRow, type RecycleResults, type Tool } from "../api";
import { FileToggle, Footer, ResultItem, Working } from "../components/cleaning";
import { RecycleDialog } from "../components/RecycleDialog";
import { Button, Dialog, Heading, Label, Notice } from "../components/ui";
import { formatCount, formatDate, formatSize } from "../lib/format";
import type { DeveloperState } from "../lib/useDeveloper";
import { useKeptFocus } from "../lib/view";

export function Developer({ developer }: { developer: DeveloperState }) {
  const { stage, error, setError, open } = developer;
  useEffect(open, []);
  useKeptFocus(`${developer.folders?.length} ${developer.plan === null} ${error}`);
  return (
    <div className="flex min-h-full flex-col gap-6 px-8 pt-8 pb-6">
      {error && <Notice tone="danger" action={<Button onClick={() => setError("")}>Close</Button>}>{error}</Notice>}
      {stage === "cleaning" ? (
        <Working {...developer} title="Deleting node_modules" done="removed" />
      ) : stage === "done" ? (
        <Results developer={developer} />
      ) : stage === "preview" ? (
        <Preview developer={developer} />
      ) : (
        <>
          <Heading title="Developer">Space used by web development tools and projects. Nothing here is chosen for you.</Heading>
          <Projects developer={developer} />
          <Tools developer={developer} />
        </>
      )}
    </div>
  );
}

function Section({ id, title, about, action, children }: { id: string; title: string; about: ReactNode; action?: ReactNode; children?: ReactNode }) {
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3">
      <div className="flex items-end justify-between gap-6">
        <div>
          <div className="flex items-center gap-2.5">
            <h2 id={id} className="text-base font-semibold">{title}</h2>
            {id !== "projects" && <Label safe={false} />}
          </div>
          <p className="mt-1 max-w-[70ch] text-quiet">{about}</p>
        </div>
        {action}
      </div>
      {children}
    </section>
  );
}

const list = "divide-y divide-line rounded-lg border border-line bg-surface";

function Projects({ developer }: { developer: DeveloperState }) {
  const { stage, folders, finds, modules, setModules, backups, setBackups, plan, setPlan, running } = developer;
  const [moved, setMoved] = useState<RecycleResults | null>(null);
  const busy = stage !== "ready" || running !== "";
  const usable = folders?.some((f) => !f.problem);
  const sum = (rows: { id: number; size: number }[], chosen: ReadonlySet<number>) => rows.reduce((total, r) => total + (chosen.has(r.id) ? r.size : 0), 0);
  return (
    <>
      <Section id="projects" title="Your project folders" about="Choose the folders that hold your projects. The app only searches inside these, on any drive." action={
        <div className="flex gap-2">
          <Button disabled={busy || !folders} onClick={() => developer.changeFolders(api.pickProjectFolder())}>Add folder…</Button>
          <Button look="primary" disabled={busy || !usable} onClick={() => { setMoved(null); void developer.search(); }}>{finds ? "Search again" : "Search"}</Button>
        </div>
      }>
        <ul className={list}>
          {folders?.map((f) => (
            <li key={f.path} className="flex items-center justify-between gap-4 py-2 pr-2 pl-4">
              <span className="min-w-0">
                <span className="selectable break-all">{f.path}</span>
                {f.problem && <span className="block text-warn">{f.problem}</span>}
              </span>
              <Button disabled={busy} aria-label={`Stop searching ${f.path}`} onClick={() => developer.changeFolders(api.unpickProjectFolder(f.path))}>Remove</Button>
            </li>
          ))}
          {folders?.length === 0 && <li className="px-4 py-5 text-quiet">No folders yet. Add the folder that holds your projects to start.</li>}
        </ul>
      </Section>
      {stage === "searching" && <Working {...developer} title="Searching your project folders" />}
      {stage === "previewing" && <Working {...developer} title="Listing the files" done="found" />}
      {finds && (
        <>
          {finds.unread > 0 && <Notice>{formatCount(finds.unread, "folder")} couldn't be searched, so this list may be incomplete.</Notice>}
          <Section id="modules" title="node_modules folders" about="Packages that npm, pnpm or Yarn installed for a project. The project doesn't run until you install them again." action={
            <Button disabled={busy || modules.size === 0} onClick={developer.previewModules}>Preview {modules.size ? formatSize(sum(finds.modules, modules)) : "files"}</Button>
          }>
            <Choices label="node_modules folders" empty="No node_modules folders found." rows={finds.modules} chosen={modules} onChange={setModules} disabled={busy} name={(m) => m.path}>
              {(m) => <Module row={m} />}
            </Choices>
          </Section>
          <Section id="backups" title="Large backups" about="Files of 10 MB or more that end in .zip, .sql, .gz, .wpress or .bak. Look at each one, because it may be your only copy." action={
            <Button disabled={busy || backups.size === 0} onClick={() => { setMoved(null); void developer.prepareBackups(); }}>Move to Recycle Bin…</Button>
          }>
            {moved && <Moved results={moved} />}
            <Choices label="Backups" empty="No large backups found." rows={finds.backups} chosen={backups} onChange={setBackups} disabled={busy} name={(b) => b.path}>
              {(b) => (
                <>
                  <span className="font-medium break-all">{b.path}</span>
                  <span className="block text-quiet">Changed {formatDate(b.modified)}</span>
                </>
              )}
            </Choices>
          </Section>
        </>
      )}
      {plan && <RecycleDialog plan={plan} onClose={() => setPlan(null)} onMoved={(r) => { setPlan(null); setMoved(r); void developer.search(); }} />}
    </>
  );
}

function Moved({ results }: { results: RecycleResults }) {
  return (
    <Notice tone={results.problem || results.skipped.length ? "warn" : "info"}>
      <strong>{formatCount(results.moved, "file")} moved to the Recycle Bin</strong> ({formatSize(results.size)}). The space is free again after you empty it. {results.problem}
      {results.skipped.map((s) => <p key={s.path} className="mt-1 break-all">Left in place: {s.path}. {s.reason}</p>)}
    </Notice>
  );
}

interface ChoicesProps<T> {
  label: string;
  empty: string;
  rows: T[];
  chosen: ReadonlySet<number>;
  onChange: (chosen: ReadonlySet<number>) => void;
  disabled: boolean;
  name: (row: T) => string;
  children: (row: T) => ReactNode;
}

function Choices<T extends { id: number; size: number }>({ label, empty, rows, chosen, onChange, disabled, name, children }: ChoicesProps<T>) {
  const choose = (id: number, on: boolean) => {
    const next = new Set(chosen);
    if (on) next.add(id);
    else next.delete(id);
    onChange(next);
  };
  return (
    <ul aria-label={label} className={list}>
      {rows.map((row) => (
        <li key={row.id}>
          <label className="grid grid-cols-[auto_minmax(0,1fr)_auto] gap-x-4 px-5 py-3">
            <input type="checkbox" className="mt-0.5 size-4 accent-accent" aria-label={`${name(row)}, ${formatSize(row.size)}`} checked={chosen.has(row.id)} disabled={disabled} onChange={(e) => choose(row.id, e.target.checked)} />
            <span>{children(row)}</span>
            <strong className="text-right font-display text-base font-semibold tabular-nums">{formatSize(row.size)}</strong>
          </label>
        </li>
      ))}
      {rows.length === 0 && <li className="px-4 py-5 text-quiet">{empty}</li>}
    </ul>
  );
}

function Module({ row }: { row: ModuleRow }) {
  return (
    <>
      <span className="font-semibold">{row.name}</span>
      <span className="block break-all text-quiet">{row.path}</span>
      <span className="block text-quiet">Project last changed {formatDate(row.lastActivity)}</span>
      <Warnings row={row} />
    </>
  );
}

function Warnings({ row }: { row: ModuleRow }) {
  return (
    <>
      {row.noLockfile && <span className="mt-1 block text-warn">No lockfile, so installing again may give you different package versions.</span>}
      {row.sharedStore && <span className="mt-1 block text-quiet">Uses pnpm, which shares files between projects. Less space may be freed than shown.</span>}
    </>
  );
}

function Preview({ developer }: { developer: DeveloperState }) {
  const { preview, finds, back, clean } = developer;
  const [asking, setAsking] = useState(false);
  if (!preview || !finds) return null;
  const rows = preview.found.map((found) => ({ found, row: finds.modules.find((m) => String(m.id) === found.category)! }));
  const chosen = rows.filter((r) => r.found.files > 0);
  const files = chosen.reduce((sum, r) => sum + r.found.files, 0);
  const size = chosen.reduce((sum, r) => sum + r.found.size, 0);
  const risky = chosen.filter((r) => r.row.noLockfile);
  return (
    <>
      <Heading title="Preview" aside={<Button onClick={back}>Back</Button>}>
        Only what is listed here will be deleted. Files that change or are in use by then are skipped.
      </Heading>
      <ul className="flex flex-col gap-3">
        {rows.map(({ found, row }) => (
          <li key={row.id} className="flex flex-col gap-3 rounded-lg border border-line bg-surface px-5 py-4">
            <div className="flex items-start justify-between gap-6">
              <div>
                <h2 className="font-semibold">{row.name}</h2>
                <p className="break-all text-quiet">{row.path}\node_modules</p>
                <Warnings row={row} />
                {found.notes.map((note) => <p key={note} className="mt-2 rounded bg-raised px-3 py-2">{note}</p>)}
              </div>
              <p className="min-w-28 text-right tabular-nums">
                <strong className="block font-display text-base font-semibold">{formatSize(found.size)}</strong>
                <span className="text-quiet">{formatCount(found.files, "file")}</span>
              </p>
            </div>
            {found.files > 0 && <FileToggle id={`${preview.number} ${found.category}`} name={row.name} load={(offset, limit) => api.previewFiles(preview.number, found.category, offset, limit)} />}
          </li>
        ))}
      </ul>
      <Footer>
        <p className="tabular-nums"><strong className="font-semibold">{formatSize(size)}</strong> in {formatCount(files, "file")}</p>
        <Button look="primary" disabled={files === 0} onClick={() => setAsking(true)}>Delete…</Button>
      </Footer>
      {asking && (
        <Dialog title={`Delete ${formatCount(chosen.length, "node_modules folder")}?`} onCancel={() => setAsking(false)} actions={<Button look="danger" onClick={clean}>Delete {formatSize(size)}</Button>}>
          <p>{formatCount(files, "file")} will be <strong>deleted permanently</strong>. They don't go to the Recycle Bin. To use these projects again, install their packages first.</p>
          {risky.length > 0 && <Notice tone="warn"><strong>No lockfile:</strong> {risky.map((r) => r.row.name).join(", ")}. Installing again may give you different package versions.</Notice>}
        </Dialog>
      )}
    </>
  );
}

function Results({ developer }: { developer: DeveloperState }) {
  const { results, finds, search } = developer;
  if (!results || !finds) return null;
  const partly = results.reports.some((r) => r.skipped > 0);
  return (
    <>
      <Heading title={results.cancelled ? "Cleanup stopped" : "Cleanup finished"} aside={<Button look="primary" onClick={search}>Back to projects</Button>}>
        {results.cancelled ? "You cancelled it. This is what was already done." : partly ? "Some files were left in place. Close your editor and dev servers, then try again." : "Everything in the preview was removed."}
      </Heading>
      {results.problem && <Notice tone="danger">{results.problem}</Notice>}
      <p role="status">
        <strong className="block font-display text-3xl font-semibold tabular-nums">{formatSize(results.freed)}</strong>
        <span className="text-quiet">freed on this PC</span>
      </p>
      <ul className="flex flex-col gap-3">
        {results.reports.map((r) => (
          <ResultItem key={r.category} name={finds.modules.find((m) => String(m.id) === r.category)?.name ?? r.category} item="file" report={{ ...r, preview: results.number }}
            partly={<p className="mt-1 text-warn"><strong>Partly removed.</strong> This project won't run until you install its packages again.</p>} />
        ))}
      </ul>
    </>
  );
}

function Tools({ developer }: { developer: DeveloperState }) {
  const { stage, tools, lookingAtTools, running, toolResults, lookAtTools, runTool } = developer;
  const [asking, setAsking] = useState<Tool | null>(null);
  const busy = stage !== "ready" || running !== "" || lookingAtTools;
  return (
    <Section id="tools" title="Caches of npm, Composer and Docker" about="Each tool cleans its own cache with the command shown. Sizes are estimates, and there is no file list." action={
      <Button disabled={busy} onClick={lookAtTools}>Check again</Button>
    }>
      {!tools && lookingAtTools && <p role="status" className="text-quiet">Checking which tools you have…</p>}
      {tools && (
        <ul className={list}>
          {tools.tools.map((t) => (
            <li key={t.id} className="grid grid-cols-[minmax(0,1fr)_auto] gap-x-6 px-5 py-4">
              <div>
                <h3 className="font-semibold">{t.name}</h3>
                <p className="mt-1 max-w-[75ch] text-quiet">{t.about}</p>
                <p className="mt-2"><code className="selectable rounded bg-raised px-2 py-1 text-xs">{t.command}</code></p>
                {t.problem && <p className="mt-2 text-warn">{t.problem}</p>}
                {toolResults.has(t.id) && <ToolDone result={toolResults.get(t.id)!} />}
              </div>
              <div className="flex flex-col items-end gap-2">
                <p className="tabular-nums">{t.problem ? <span className="text-quiet">Unavailable</span> : <strong className="font-display text-base font-semibold">{formatSize(t.size)}</strong>}</p>
                {running === t.id ? <Button disabled={developer.stopping} onClick={developer.stop}>{developer.stopping ? "Stopping…" : "Cancel"}</Button>
                  : <Button disabled={busy || t.problem !== "" || t.size === 0} aria-label={`Clean ${t.name}`} onClick={() => setAsking(t)}>Clean…</Button>}
              </div>
            </li>
          ))}
        </ul>
      )}
      {tools && tools.docker.length > 0 && (
        <p className="text-quiet">Docker uses in all: {tools.docker.map((u) => `${u.name.toLowerCase()} ${formatSize(u.size)}`).join(", ")}. This app never removes containers or volumes.</p>
      )}
      {asking && (
        <Dialog title={`Clean the ${asking.name}?`} onCancel={() => setAsking(null)} actions={<Button look="danger" onClick={() => { setAsking(null); void runTool(asking.id); }}>Run this command</Button>}>
          <p>This runs the command below. It <strong>permanently deletes</strong> about {formatSize(asking.size)}.</p>
          <div className="selectable rounded-md bg-raised px-3 py-2">
            <code className="block break-all">{asking.command}</code>
            <span className="mt-1 block text-xs break-all text-quiet">Program: {asking.program}</span>
          </div>
          <p className="text-quiet">{asking.about}</p>
        </Dialog>
      )}
    </Section>
  );
}

function ToolDone({ result }: { result: { freed: number; problem: string } }) {
  return result.problem ? <p role="alert" className="mt-2 text-danger">{result.problem}</p> : <p role="status" className="mt-2 font-medium text-accent">Cleaned about {formatSize(result.freed)}.</p>;
}
