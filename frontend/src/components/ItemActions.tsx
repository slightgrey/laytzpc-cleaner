import { useState } from "react";
import { api, type Item } from "../api";
import { icons } from "./icons";
import { IconButton } from "./ui";

export function ItemActions({ item, name, tabIndex, onError }: { item: Item; name: string; tabIndex: number; onError: (error: unknown) => void }) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try {
      await api.copyPath(item);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch (error) {
      onError(error);
    }
  };
  return (
    <span className="flex justify-end gap-0.5">
      <IconButton label={`Show ${name} in File Explorer`} icon={icons.show} tabIndex={tabIndex} data-control="show" onClick={() => api.showInExplorer(item).catch(onError)} />
      <IconButton label={copied ? "Path copied" : `Copy path of ${name}`} icon={copied ? <span className="text-xs font-bold text-accent">✓</span> : icons.copy} tabIndex={tabIndex} data-control="copy" onClick={copy} />
    </span>
  );
}
