import { useEffect, useState } from "react";
import { api, type Preferences } from "../api";
import { Button, Dialog, Heading, Notice } from "../components/ui";
import { errorText } from "../lib/format";
import { useKeptFocus } from "../lib/view";

export function Settings() {
  const [value, setValue] = useState<Preferences | null>(null);
  const [error, setError] = useState("");
  const [resetting, setResetting] = useState(false);
  useKeptFocus(`${value?.excludes.length} ${value?.damaged} ${error}`);
  const update = async (change: Promise<Preferences>) => {
    try {
      setError("");
      setValue(await change);
    } catch (e) {
      setError(errorText(e));
    }
  };
  useEffect(() => void update(api.preferences()), []);

  return (
    <div className="flex flex-col gap-6 px-8 pt-8 pb-6">
      <Heading title="Settings" />
      {error && <Notice tone="danger" action={<Button onClick={() => setError("")}>Close</Button>}>{error}</Notice>}
      {value?.damaged && (
        <Notice tone="warn" action={<Button onClick={() => setResetting(true)}>Reset settings…</Button>}>
          <strong>Your settings file can't be read.</strong> The app doesn't know what you excluded, so it won't delete anything until you reset it.
        </Notice>
      )}
      {resetting && (
        <Dialog title="Reset settings?" onCancel={() => setResetting(false)} actions={<Button look="danger" onClick={() => { setResetting(false); void update(api.resetPreferences()); }}>Reset settings</Button>}>
          <p>This empties your exclude list. Add your files and folders again before you clean up.</p>
        </Dialog>
      )}
      <section aria-labelledby="excludes" className="flex flex-col gap-3">
        <div className="flex items-end justify-between gap-6">
          <div>
            <h2 id="excludes" className="text-base font-semibold">Never delete these</h2>
            <p className="mt-1 max-w-[70ch] text-quiet">This app never deletes or recycles anything on this list, including everything inside a listed folder. The list counts for every drive.</p>
          </div>
          <div className="flex gap-2">
            <Button disabled={!value || value.damaged} onClick={() => update(api.exclude(true))}>Add folder…</Button>
            <Button disabled={!value || value.damaged} onClick={() => update(api.exclude(false))}>Add file…</Button>
          </div>
        </div>
        <ul className="divide-y divide-line rounded-lg border border-line bg-surface">
          {value?.excludes.map((path) => (
            <li key={path} className="flex items-center justify-between gap-4 py-2 pr-2 pl-4">
              <span className="selectable break-all">{path}</span>
              <Button onClick={() => update(api.include(path))} aria-label={`Remove ${path} from the list`}>Remove</Button>
            </li>
          ))}
          {value?.excludes.length === 0 && <li className="px-4 py-5 text-quiet">Nothing is excluded yet.</li>}
        </ul>
      </section>
    </div>
  );
}
