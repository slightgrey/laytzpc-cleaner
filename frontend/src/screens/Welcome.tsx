import type { ReactNode } from "react";
import { Button } from "../components/ui";

/** Shown once, before anything else. */
export function Welcome({ name, onDone }: { name: string; onDone: () => void }) {
  return (
    <main className="flex h-full flex-col overflow-y-auto">
      <div className="m-auto flex w-full max-w-3xl flex-col gap-7 p-8">
        <header>
          <h1 className="font-display text-3xl font-semibold tracking-tight">Welcome to {name}</h1>
          <p className="mt-2 max-w-[65ch] text-base text-quiet">See what uses your disk space, and remove what you don't need. You see what will go before anything is deleted, and nothing happens until you confirm.</p>
        </header>
        <div className="grid grid-cols-2 gap-5">
          <Side title="What it can remove">
            <li><strong>Temporary files, caches and crash reports.</strong> They are deleted permanently.</li>
            <li><strong>Big files you pick yourself.</strong> They go to the Recycle Bin, so you can restore them.</li>
            <li><strong>What's in the Recycle Bin,</strong> if you ask for it. It always asks separately.</li>
            <li><strong>Leftovers of web development,</strong> such as node_modules folders.</li>
          </Side>
          <Side title="What it leaves alone">
            <li><strong>Your documents, photos and downloads,</strong> unless you pick a file yourself.</li>
            <li><strong>Browser passwords, cookies and history.</strong></li>
            <li><strong>Installed programs</strong> and the files Windows needs.</li>
            <li><strong>Anything you exclude</strong> in Settings.</li>
          </Side>
        </div>
        <div className="flex items-center justify-between gap-6">
          <p className="text-quiet">Scanning only looks. The app itself sends nothing over the internet, unless you turn on update checks later.</p>
          <Button look="primary" autoFocus onClick={onDone}>Get started</Button>
        </div>
      </div>
    </main>
  );
}

function Side({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="rounded-lg border border-line bg-surface px-5 py-4">
      <h2 className="text-base font-semibold">{title}</h2>
      <ul className="mt-3 flex list-disc flex-col gap-2.5 pl-4 marker:text-quiet">{children}</ul>
    </section>
  );
}
