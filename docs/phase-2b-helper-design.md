# Phase 2B design: the admin helper

Written on 24 December 2026. You approved the design in advance and asked for it in writing. **Please read "Risks that remain" before you run the helper as admin.**

## Overview

The app always runs as a standard user. For two categories, Windows temp and the Windows Update cache, it starts a small second program, `laytzpc-cleaner-helper.exe`, and Windows shows its admin prompt. The helper is separate from the app so that no UI or browser code ever runs as admin.

```
App (standard user)                        Helper (admin)
  creates a private pipe
  starts the helper  ── admin prompt ──►   checks who is on the other end of the pipe
  "check these categories" ────────────►   scans, keeps its own file list
                     ◄───────────────────  snapshot ID, counts, sizes
  shows the preview, asks to confirm
  "clean snapshot X" ──────────────────►   checks every file again and deletes it
  writes the log     ◄── one line per file ──   waits for each answer before going on
                     ◄───────────────────  totals, then the helper closes
```

## How they find each other

1. The app creates a named pipe with a random 128-bit name. Only this user and administrators may open it, and only from this PC. It accepts one connection.
2. The app starts the helper by full path, from its own folder, passing the pipe name and its own process ID.
3. The helper asks Windows which process owns the pipe. It must be the given process, and its program file must be `laytzpc-cleaner.exe` in the helper's own folder.
4. The app asks Windows which process connected. It must be the helper it started. Anything else is disconnected.
5. The helper connects anonymously, so the app's side of the pipe can't borrow its admin rights.

## Messages

| From the app | Contents |
|---|---|
| `scan` | category IDs, exclude list |
| `files` | snapshot ID, category ID, page |
| `clean` | snapshot ID, category IDs, exclude list |
| `ack` | whether the last log line was saved |
| `cancel` | nothing |

**No message can name something to delete.** The only paths are those in the exclude list, which can only reduce what is deleted. A message with an unknown field or type, or one that is too long, makes the helper close.

| From the helper | Contents |
|---|---|
| `progress` | counts |
| `found` | snapshot ID, and counts, sizes and notes per category |
| `files` | one page of the file list |
| `entry` | one log line |
| `done` | totals per category |
| `error` | a fixed code |

## Safety

- The helper has its own copy of the rules, built in, and asks Windows where the Windows folder is. It ignores environment variables.
- It uses the same engine and safety code as the rest of the app, so every check in the [safety rules](safety-rules.md) is repeated inside the helper.
- If an admin rule's folder turns out to be a link to somewhere else, the category is skipped.
- A snapshot ID is random, works once, and stops working after a new scan or when the helper closes.
- **The helper never writes files.** Logs live in a folder that any program of the user can change, so writing there as admin would be risky. The app writes them instead. The helper waits until each line is saved, and stops if one can't be.
- The helper loads Windows libraries only from the Windows folder, never from its own.

## When the helper closes

After cleaning, on cancel, after 10 minutes without a request, when the pipe closes, and when the app's process ends for any reason. If this happens during a cleanup, it finishes the current file and restores services first.

## Windows Update cache

1. Skip it if Windows says a restart is pending, or if an update is being installed.
2. Record the state of the `wuauserv` and `bits` services. Stop only those that are running, and wait up to 30 seconds for each.
3. If one can't be stopped, restart what was stopped and skip the category.
4. Check again whether an update is being installed, then clean the contents of `SoftwareDistribution\Download`.
5. Start the services that were running before. This happens after success, failure and cancel. If a service doesn't start, the results say so.

"An update is being installed" means that one of these programs is running: `TiWorker.exe`, `TrustedInstaller.exe`, `SetupHost.exe` or `WindowsUpdateBox.exe`. This sometimes skips the category without need, which is the safer mistake.

## Risks that remain

- **The app's folder can be changed by the user's programs** unless it is in Program Files. Malware already running as you could replace the helper, and then the admin prompt would start the wrong program. The installer (Phase 5) fixes this, because it always uses Program Files. The portable version keeps this risk, so the README recommends the installer for the admin categories. Once the helper is signed, the admin prompt also shows who made it.
- **Malware already running as you could control the app itself**, and so ask the helper to clean. The most it could do is empty the two approved categories, and only after you accept the prompt.
- **If the PC loses power during step 4, services aren't restarted.** Both are normally started by Windows when needed, so this fixes itself.
