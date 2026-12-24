import { useEffect, useState } from "react";
import { api, type Category } from "../api";
import { PathList } from "../components/PathList";
import { Button, Dialog, Heading, Label, Notice } from "../components/ui";
import { recycleBin, type Finding } from "../lib/cleanup";
import { formatCount, formatSize } from "../lib/format";
import type { Cleanup } from "../lib/useCleanup";

export function CleanUp({ cleanup }: { cleanup: Cleanup }) {
  const { stage, error, setError, check } = cleanup;
  const [previewing, setPreviewing] = useState(false);
  useEffect(() => {
    if (stage === "start" && !error) void check();
  }, []);
  return (
    <div className="flex min-h-full flex-col gap-5 px-8 pt-8 pb-6">
      {error && <Notice tone="danger" action={<Button onClick={() => { setError(""); void check(); }}>Check again</Button>}>{error}</Notice>}
      {stage === "cleaning" ? (
        <Working cleanup={cleanup} title="Cleaning up" done="removed" />
      ) : stage === "done" ? (
        <Results cleanup={cleanup} />
      ) : previewing && stage === "ready" ? (
        <Preview cleanup={cleanup} onBack={() => setPreviewing(false)} />
      ) : (
        <Cards cleanup={cleanup} onPreview={() => setPreviewing(true)} />
      )}
    </div>
  );
}

function Working({ cleanup, title, done }: { cleanup: Cleanup; title: string; done: string }) {
  const { progress, stopping, stop } = cleanup;
  return (
    <section aria-label={title} className="flex items-center justify-between gap-6 rounded-lg border border-line bg-accent-soft px-5 py-4">
      <div>
        <p className="font-semibold">{stopping ? "Stopping after the current file…" : `${title}…`}</p>
        <p className="tabular-nums">{formatCount(progress?.items ?? 0, "file")} {done}, {formatSize(progress?.bytes ?? 0)}</p>
      </div>
      <Button onClick={stop} disabled={stopping}>Cancel</Button>
    </section>
  );
}

function amount(category: Category, finding: Finding) {
  if (finding.files === 0) return finding.notes.length ? "Skipped" : "Nothing to clean";
  return `${formatCount(finding.files, category.id === recycleBin ? "item" : "file")}`;
}

function Cards({ cleanup, onPreview }: { cleanup: Cleanup; onPreview: () => void }) {
  const { stage, categories, found, selection, check, checkAdmin, adminError } = cleanup;
  const admin = categories.filter((c) => c.admin);
  const checked = admin.some((c) => found.has(c.id));
  const total = selection.size + (selection.bin?.size ?? 0);
  return (
    <>
      <Heading title="Clean up" aside={<Button onClick={check} disabled={stage === "checking"}>Check again</Button>}>
        Choose what to clean. You'll see every file before anything is deleted.
      </Heading>
      {stage === "checking" && <Working cleanup={cleanup} title="Checking what can be cleaned" done="found" />}
      <CategoryList cleanup={cleanup} categories={categories.filter((c) => !c.admin)} />
      {admin.length > 0 && (
        <section aria-labelledby="admin" className="flex flex-col gap-3">
          <div className="flex items-end justify-between gap-6">
            <div>
              <h2 id="admin" className="text-base font-semibold">Files that belong to Windows</h2>
              <p className="mt-1 max-w-[70ch] text-quiet">
                {checked ? "You gave admin permission. It ends after this cleanup, or after 10 minutes without use." : "These need admin permission to check. Windows asks you once, for checking and cleaning."}
              </p>
            </div>
            <Button onClick={checkAdmin} disabled={stage !== "ready"}>{checked ? "Check these again" : "Give permission and check"}</Button>
          </div>
          {adminError && <Notice tone="warn">{adminError}</Notice>}
          <CategoryList cleanup={cleanup} categories={admin} />
        </section>
      )}
      <Footer>
        <p role="status" className="tabular-nums">
          {stage !== "ready" ? "" : selection.categories.length ? <><strong className="font-semibold">{formatSize(total)}</strong> selected</> : "Nothing selected"}
        </p>
        <Button look="primary" disabled={stage !== "ready" || selection.categories.length === 0} onClick={onPreview}>Preview files</Button>
      </Footer>
    </>
  );
}

function CategoryList({ cleanup, categories }: { cleanup: Cleanup; categories: Category[] }) {
  const { stage, found, chosen, choose } = cleanup;
  return (
    <ul className="flex flex-col divide-y divide-line rounded-lg border border-line bg-surface">
      {categories.map((c) => {
        const finding = found.get(c.id);
        const empty = finding?.files === 0;
        const off = empty || (c.admin && !finding);
        return (
          <li key={c.id} className="grid grid-cols-[auto_minmax(0,1fr)_auto] gap-x-4 px-5 py-4">
            <input id={`choose-${c.id}`} type="checkbox" className="mt-0.5 size-4 accent-accent" checked={chosen.has(c.id) && !off} disabled={off} onChange={(e) => choose(c.id, e.target.checked)} aria-describedby={`about-${c.id}`} />
            <div>
              <div className="flex items-center gap-2.5">
                <label htmlFor={`choose-${c.id}`} className="font-semibold">{c.name}</label>
                <Label safe={c.safe} />
              </div>
              <p id={`about-${c.id}`} className="mt-1 max-w-[75ch] text-quiet">{c.description}</p>
              {finding?.notes.map((note) => <p key={note} className="mt-2 max-w-[75ch] rounded bg-raised px-3 py-2">{note}</p>)}
            </div>
            <p className="w-32 text-right tabular-nums">
              {finding && !empty && <strong className="block font-display text-base font-semibold">{formatSize(finding.size)}</strong>}
              <span className="text-quiet">{finding ? amount(c, finding) : c.admin ? "Needs admin permission to check" : stage === "checking" ? "Checking…" : "Not checked"}</span>
            </p>
          </li>
        );
      })}
    </ul>
  );
}

function Footer({ children }: { children: React.ReactNode }) {
  return <div className="sticky bottom-0 -mx-8 mt-auto -mb-6 flex items-center justify-between gap-4 border-t border-line bg-page px-8 py-3">{children}</div>;
}

function Preview({ cleanup, onBack }: { cleanup: Cleanup; onBack: () => void }) {
  const { selection, found, clean } = cleanup;
  const [asking, setAsking] = useState<"" | "files" | "bin">("");
  const { bin, files, size } = selection;
  const next = () => (bin ? setAsking("bin") : void clean(false));
  return (
    <>
      <Heading title="Preview" aside={<Button onClick={onBack}>Back</Button>}>
        Only what is listed here will be deleted. Files that change or are in use by then are skipped.
      </Heading>
      <ul className="flex flex-col gap-3">
        {selection.categories.map((c) => <PreviewCategory key={c.id} category={c} finding={found.get(c.id)!} />)}
      </ul>
      <Footer>
        <p className="tabular-nums">
          {files > 0 && <><strong className="font-semibold">{formatSize(size)}</strong> in {formatCount(files, "file")}</>}
          {files > 0 && bin && ", plus "}
          {bin && <><strong className="font-semibold">{formatSize(bin.size)}</strong> in the Recycle Bin</>}
        </p>
        <Button look="primary" onClick={() => (files > 0 ? setAsking("files") : setAsking("bin"))}>Clean up…</Button>
      </Footer>
      {asking === "files" && (
        <Dialog title={`Delete ${formatCount(files, "file")}?`} onCancel={() => setAsking("")} actions={<Button look="danger" onClick={next}>Delete {formatSize(size)}</Button>}>
          <p>These files are <strong>deleted permanently</strong>. They don't go to the Recycle Bin, because that wouldn't free any space.</p>
          <ul className="list-disc pl-5 text-quiet">
            {selection.categories.filter((c) => c.id !== recycleBin).map((c) => <li key={c.id}>{c.name}: {formatSize(found.get(c.id)!.size)}</li>)}
          </ul>
        </Dialog>
      )}
      {asking === "bin" && bin && (
        <Dialog title="Empty the Recycle Bin?" onCancel={() => setAsking("")} actions={<>
          {files > 0 && <Button onClick={() => clean(false)}>Leave it, clean the rest</Button>}
          <Button look="danger" onClick={() => clean(true)}>Empty Recycle Bin</Button>
        </>}>
          <p>This <strong>permanently deletes</strong> {formatCount(bin.files, "item")} ({formatSize(bin.size)}) that you deleted earlier. They can't be restored afterwards.</p>
          <Bins finding={bin} />
        </Dialog>
      )}
    </>
  );
}

function Bins({ finding }: { finding: Finding }) {
  return (
    <ul className="tabular-nums">
      {finding.bins.map((b) => <li key={b.drive}>Drive {b.drive.slice(0, 2)} {formatCount(b.items, "item")}, {formatSize(b.size)}</li>)}
    </ul>
  );
}

function PreviewCategory({ category, finding }: { category: Category; finding: Finding }) {
  const [open, setOpen] = useState(false);
  const isBin = category.id === recycleBin;
  return (
    <li className="flex flex-col gap-3 rounded-lg border border-line bg-surface px-5 py-4">
      <div className="flex items-start justify-between gap-6">
        <div>
          <div className="flex items-center gap-2.5">
            <h2 className="font-semibold">{category.name}</h2>
            <Label safe={category.safe} />
          </div>
          <p className="mt-1 max-w-[75ch] text-quiet">{category.description}</p>
        </div>
        <p className="min-w-28 text-right tabular-nums">
          <strong className="block font-display text-base font-semibold">{formatSize(finding.size)}</strong>
          <span className="text-quiet">{amount(category, finding)}</span>
        </p>
      </div>
      {isBin ? (
        <>
          <Bins finding={finding} />
          <p className="text-quiet">Windows reports only a total here, so there is no file list. Open the Recycle Bin on your desktop to look through it.</p>
        </>
      ) : (
        <Button className="w-fit" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? "Hide files" : "Show files"}</Button>
      )}
      {open && <PathList id={`${finding.preview} ${category.id}`} label={`Files in ${category.name}`} load={(offset, limit) => api.previewFiles(finding.preview, category.id, offset, limit)} />}
    </li>
  );
}

function Results({ cleanup }: { cleanup: Cleanup }) {
  const { results, categories, check } = cleanup;
  if (!results) return null;
  const skipped = results.reports.reduce((sum, r) => sum + r.skipped, 0);
  return (
    <>
      <Heading title={results.cancelled ? "Cleanup stopped" : "Cleanup finished"} aside={<Button look="primary" onClick={check}>Check again</Button>}>
        {results.cancelled ? "You cancelled it. This is what was already done." : skipped > 0 ? "Some items were left in place. That's normal for files that are in use." : "Everything in the preview was removed."}
      </Heading>
      {results.problem && <Notice tone="danger">{results.problem}</Notice>}
      <p role="status">
        <strong className="block font-display text-3xl font-semibold tabular-nums">{formatSize(results.freed)}</strong>
        <span className="text-quiet">freed on this PC</span>
      </p>
      <ul className="flex flex-col gap-3">
        {results.reports.map((r) => (
          <ResultCategory key={r.category} name={categories.find((c) => c.id === r.category)?.name ?? r.category} item={r.category === recycleBin ? "item" : "file"} report={r} />
        ))}
      </ul>
    </>
  );
}

function ResultCategory({ name, item, report }: { name: string; item: string; report: NonNullable<Cleanup["results"]>["reports"][number] }) {
  const [open, setOpen] = useState(false);
  return (
    <li className="flex flex-col gap-3 rounded-lg border border-line bg-surface px-5 py-4">
      <div className="flex items-center justify-between gap-6">
        <div>
          <h2 className="font-semibold">{name}</h2>
          <p className="tabular-nums text-quiet">
            {formatCount(report.removed, item)} removed, {formatSize(report.freed)} freed{report.skipped > 0 && `, ${formatCount(report.skipped, "item")} left in place`}
          </p>
        </div>
        {report.skipped > 0 && <Button aria-expanded={open} onClick={() => setOpen(!open)}>{open ? "Hide reasons" : "Show reasons"}</Button>}
      </div>
      {open && <PathList id={`skipped ${report.preview} ${report.category}`} label={`Items left in place in ${name}`} load={(offset, limit) => api.cleanSkipped(report.preview, report.category, offset, limit)} />}
    </li>
  );
}
