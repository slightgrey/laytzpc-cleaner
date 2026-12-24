import { useEffect, useState } from "react";
import { api, type Category } from "../api";
import { FileToggle, Footer, ResultItem, Working } from "../components/cleaning";
import { Button, Dialog, Heading, Label, Notice } from "../components/ui";
import { recycleBin, type Finding } from "../lib/cleanup";
import { formatCount, formatSize } from "../lib/format";
import type { Cleanup } from "../lib/useCleanup";
import { useNewView } from "../lib/view";

export function CleanUp({ cleanup, windowsDrive }: { cleanup: Cleanup; windowsDrive: string }) {
  const { stage, error, setError, check } = cleanup;
  const [previewing, setPreviewing] = useState(false);
  useNewView(String(previewing));
  useEffect(() => {
    if (stage === "start" && !error) void check();
  }, []);
  return (
    <div className="flex min-h-full flex-col gap-5 px-8 pt-8 pb-6">
      {error && <Notice tone="danger" action={<Button onClick={() => { setError(""); void check(); }}>Check again</Button>}>{error}</Notice>}
      {stage === "cleaning" ? (
        <Working {...cleanup} title="Cleaning up" done="removed" />
      ) : stage === "done" ? (
        <Results cleanup={cleanup} />
      ) : previewing && stage === "ready" ? (
        <Preview cleanup={cleanup} onBack={() => setPreviewing(false)} />
      ) : (
        <Cards cleanup={cleanup} windowsDrive={windowsDrive} onPreview={() => setPreviewing(true)} />
      )}
    </div>
  );
}

function amount(category: Category, finding: Finding) {
  if (finding.files === 0) return finding.notes.length ? "Skipped" : "Nothing to clean";
  return `${formatCount(finding.files, category.id === recycleBin ? "item" : "file")}`;
}

function Cards({ cleanup, windowsDrive, onPreview }: { cleanup: Cleanup; windowsDrive: string; onPreview: () => void }) {
  const { drive, stage, categories, found, selection, check, checkAdmin, adminError } = cleanup;
  // Only what this drive can have is shown, which is known after the check.
  const admin = categories.filter((c) => c.admin && drive === windowsDrive);
  const own = categories.filter((c) => !c.admin && (found.get(c.id)?.here || !!found.get(c.id)?.notes.length));
  const checked = admin.some((c) => found.has(c.id));
  const total = selection.size + (selection.bin?.size ?? 0);
  return (
    <>
      <Heading title={`Clean up drive ${drive}`} aside={<Button onClick={check} disabled={stage === "checking"}>Check again</Button>}>
        Only files on drive {drive} are included. You'll see what is in each item before anything is deleted.{drive !== windowsDrive && ` Windows and most apps keep their temporary files on drive ${windowsDrive}, so there is less to clean here.`}
      </Heading>
      {stage === "checking" && <Working {...cleanup} title={`Checking drive ${drive}`} done="found" />}
      {own.length > 0 && <CategoryList cleanup={cleanup} categories={own} />}
      {stage === "ready" && own.length === 0 && admin.length === 0 && <p className="rounded-lg border border-line bg-surface px-5 py-6 text-quiet">This app has nothing to clean on drive {drive}. Scan it to find big files instead.</p>}
      {admin.length > 0 && stage !== "start" && (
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

function Preview({ cleanup, onBack }: { cleanup: Cleanup; onBack: () => void }) {
  const { drive, selection, found, clean } = cleanup;
  const [asking, setAsking] = useState<"" | "files" | "bin">("");
  const { bin, files, size } = selection;
  const next = () => (bin ? setAsking("bin") : void clean(false));
  return (
    <>
      <Heading title={`Preview for drive ${drive}`} aside={<Button onClick={onBack}>Back</Button>}>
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
        <Dialog title={`Delete ${formatCount(files, "file")} from drive ${drive}?`} onCancel={() => setAsking("")} actions={<Button look="danger" onClick={next}>Delete {formatSize(size)}</Button>}>
          <p>These files are <strong>deleted permanently</strong>. They don't go to the Recycle Bin, because that wouldn't free any space.</p>
          <ul className="list-disc pl-5 text-quiet">
            {selection.categories.filter((c) => c.id !== recycleBin).map((c) => <li key={c.id}>{c.name}: {formatSize(found.get(c.id)!.size)}</li>)}
          </ul>
        </Dialog>
      )}
      {asking === "bin" && bin && (
        <Dialog title={`Empty the Recycle Bin of drive ${drive}?`} onCancel={() => setAsking("")} actions={<>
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
        <FileToggle id={`${finding.preview} ${category.id}`} name={category.name} load={(offset, limit) => api.previewFiles(finding.preview, category.id, offset, limit)} />
      )}
    </li>
  );
}

function Results({ cleanup }: { cleanup: Cleanup }) {
  const { drive, results, categories, check } = cleanup;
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
        <span className="text-quiet">freed on drive {drive}</span>
      </p>
      <ul className="flex flex-col gap-3">
        {results.reports.map((r) => (
          <ResultItem key={r.category} name={categories.find((c) => c.id === r.category)?.name ?? r.category} item={r.category === recycleBin ? "item" : "file"} report={r} />
        ))}
      </ul>
    </>
  );
}
