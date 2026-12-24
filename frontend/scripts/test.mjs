// Vitest loads itself twice when the current folder starts with a lowercase
// drive letter (d:\ instead of D:\), so start it from the folder's real name.
import { spawnSync } from "node:child_process";
import { realpathSync } from "node:fs";

const cwd = realpathSync.native(process.cwd()).replace(/^[a-z]:/, (drive) => drive.toUpperCase());
const run = spawnSync(process.execPath, [`${cwd}/node_modules/vitest/vitest.mjs`, "run", ...process.argv.slice(2)], { cwd, stdio: "inherit" });
process.exit(run.status ?? 1);
