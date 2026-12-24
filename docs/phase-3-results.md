# Phase 3 results: Developer cleanup

Tested on 24 December 2026 on Windows 11 Pro (build 26300), with sample projects and pretend tools in temporary folders. **npm, Composer and Docker have never cleaned a real cache through this app yet.**

## "Done when" list

| Item | Result |
|---|---|
| A `node_modules` folder without a `package.json` beside it is never offered | Pass |
| A `node_modules` folder in an installed app or editor extension is never offered | Pass. AppData, Program Files, editor folders, and any folder that looks like an installed app are refused |
| Links inside `node_modules` are removed without touching what they point to | Pass with pnpm and workspace layouts |
| Laragon `www` source files and database folders are never offered | Pass. In `www`, only `node_modules` and listed backups are |
| Missing tools are handled cleanly, as is Docker when it isn't running | Pass with pretend tools |

## How it works

- **Project folders** are saved in the settings file. A drive root, a Windows folder or an editor folder can't be added.
- **`node_modules`** goes through the same preview, confirmation and deletion as every other cleanup. If a file is in use, the project is marked "Partly removed".
- **Tools** can only run commands from a fixed list in `internal/safety/commands.go`. The screen shows the exact command and the program's full path first. The UI sends only an ID, never a command.
- **Cache folders are checked first.** npm and Composer empty whatever folder their settings name. If that folder doesn't look like their cache, the command doesn't run.
- **Docker on another computer is refused.** The app also ignores the `DOCKER_HOST` and `DOCKER_CONTEXT` variables, so a command can't reach a server by accident.
- **Backups** of 10 MB or more are listed, never preselected, and can only go to the Recycle Bin.

## Good to know

- Deleting a pnpm project can free less than shown, because pnpm shares files between projects. The screen says so. The amount shown as freed afterwards counts only what was really freed.
- Sizes for npm, Composer and Docker are estimates.

## What you can test

1. Open **Developer**, add a folder with a project you can reinstall, and search. Searching changes nothing.
2. Check that every listed project is one of yours.
3. Delete one `node_modules`, then run `npm install` or `pnpm install` and start the project.
4. Clean the npm or Composer cache if you want to. The next install then downloads its packages again.
