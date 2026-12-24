import { useCallback, useEffect, useState } from "react";
import { api, type CleanProgress, type CleanResults, type Finds, type Preview, type ProjectFolder, type RecyclePlan, type ToolList, type ToolResult } from "../api";
import { errorText } from "./format";

export type DeveloperStage = "ready" | "searching" | "previewing" | "preview" | "cleaning" | "done";

/** Everything the Developer screen knows. Like useCleanup, it lives above the
 * screens, so that looking at another screen doesn't lose anything. */
export function useDeveloper() {
  const [stage, setStage] = useState<DeveloperStage>("ready");
  const [folders, setFolders] = useState<ProjectFolder[] | null>(null);
  const [finds, setFinds] = useState<Finds | null>(null);
  const [modules, setModules] = useState<ReadonlySet<number>>(new Set());
  const [backups, setBackups] = useState<ReadonlySet<number>>(new Set());
  const [preview, setPreview] = useState<Preview | null>(null);
  const [results, setResults] = useState<CleanResults | null>(null);
  const [plan, setPlan] = useState<RecyclePlan | null>(null);
  const [tools, setTools] = useState<ToolList | null>(null);
  const [lookingAtTools, setLookingAtTools] = useState(false);
  const [running, setRunning] = useState(""); // the tool that is cleaning now
  const [toolResults, setToolResults] = useState<ReadonlyMap<string, ToolResult>>(new Map());
  const [progress, setProgress] = useState<CleanProgress | null>(null);
  const [stopping, setStopping] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => api.onCleanProgress(setProgress), []);

  /** Runs a step, and goes to a stage that makes sense if it fails. */
  const step = async (during: DeveloperStage, onError: DeveloperStage, work: () => Promise<DeveloperStage>) => {
    setError("");
    setProgress(null);
    setStopping(false);
    setStage(during);
    try {
      setStage(await work());
    } catch (e) {
      setError(errorText(e));
      setStage(onError);
    }
  };

  const forget = () => {
    setFinds(null);
    setModules(new Set());
    setBackups(new Set());
  };

  const changeFolders = async (change: Promise<ProjectFolder[]>) => {
    setError("");
    try {
      setFolders(await change);
      forget(); // the old results may be about other folders
    } catch (e) {
      setError(errorText(e));
    }
  };

  const lookAtTools = useCallback(async () => {
    setLookingAtTools(true);
    try {
      setTools(await api.tools());
    } catch (e) {
      setError(errorText(e));
    }
    setLookingAtTools(false);
  }, []);

  /** Loads what the screen shows first. Nothing is searched yet. */
  const open = () => {
    if (!folders) void api.projectFolders().then(setFolders, (e) => setError(errorText(e)));
    if (!tools) void lookAtTools();
  };

  const search = () =>
    step("searching", "ready", async () => {
      forget();
      setResults(null);
      setFinds(await api.findProjects());
      return "ready";
    });

  const previewModules = () =>
    step("previewing", "ready", async () => {
      setPreview(await api.previewModules(finds!.number, [...modules]));
      return "preview";
    });

  /** Runs after the user confirmed. */
  const clean = () =>
    step("cleaning", "ready", async () => {
      setResults(await api.clean(preview!.number, preview!.found.filter((f) => f.files > 0).map((f) => f.category), false));
      return "done";
    });

  const prepareBackups = async () => {
    setError("");
    try {
      setPlan(await api.prepareBackups(finds!.number, [...backups]));
    } catch (e) {
      setError(errorText(e));
    }
  };

  /** Runs after the user confirmed the exact command. */
  const runTool = async (id: string) => {
    setError("");
    setStopping(false);
    setRunning(id);
    try {
      const result = await api.runTool(id);
      setToolResults((old) => new Map(old).set(id, result));
      await lookAtTools();
    } catch (e) {
      setError(errorText(e));
    }
    setRunning("");
  };

  const stop = () => {
    setStopping(true);
    void api.cancelClean();
  };

  const back = () => {
    setPreview(null);
    setStage("ready");
  };

  return {
    stage, folders, finds, modules, setModules, backups, setBackups, preview, results, plan, setPlan, tools, lookingAtTools, running, toolResults,
    progress, stopping, error, setError, open, changeFolders, search, previewModules, clean, prepareBackups, lookAtTools, runTool, stop, back,
  };
}

export type DeveloperState = ReturnType<typeof useDeveloper>;
