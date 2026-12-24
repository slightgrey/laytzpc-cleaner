import { useEffect, useState } from "react";
import { api, type Updates } from "../api";
import { errorText } from "./format";

export type UpdateCheck = ReturnType<typeof useUpdates>;

/** Looks for a new version when the app starts, but only if the user turned that on. */
export function useUpdates() {
  const [state, setState] = useState<Updates | null>(null);
  const [stage, setStage] = useState<"" | "checking" | "checked" | "installing">("");
  const [error, setError] = useState("");

  const check = async (quiet = false) => {
    setError("");
    setStage("checking");
    try {
      setState(await api.checkForUpdate());
      setStage("checked");
    } catch (e) {
      setStage("");
      if (!quiet) setError(errorText(e));
    }
  };
  const act = async (work: () => Promise<unknown>) => {
    setError("");
    try {
      await work();
    } catch (e) {
      setStage("");
      setError(errorText(e));
    }
  };

  useEffect(() => {
    void api.updates().then((u) => {
      setState(u);
      if (u.on && u.possible) void check(true); // being offline at the start isn't worth a message
    }, () => {});
  }, []);

  return {
    state,
    stage,
    error,
    check: () => check(),
    turn: (on: boolean) =>
      act(async () => {
        setState(await api.turnUpdates(on));
        setStage("");
        if (on) await check();
      }),
    install: () =>
      act(async () => {
        setStage("installing");
        await api.installUpdate();
      }),
    openPage: () => act(api.openReleases),
  };
}
