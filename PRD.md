# PRD: LaytzPC Cleaner

**App name:** LaytzPC Cleaner (use this exact spelling in the UI; keep it in one constant)
**Repo and executable name:** `laytzpc-cleaner`
**Price:** Free
**Platform:** Windows 10 version 22H2 and Windows 11, 64-bit
**Stage:** Personal use first, public release later

---

## 1. Instructions for Claude Code

- Build **one phase at a time**. Stop at the end of each phase, show the test results, and wait for approval. Phases 2A and 2B are separate phases.
- Before Phase 1, propose a short implementation plan and list any open questions.
- The folder is not a Git repository yet. Before Phase 1, run `git init` and commit this PRD and a `.gitignore` to `main`.
- Create a separate branch per phase (e.g. `phase-1-scanner`). Never push directly to `main`.
- Do not add AI attribution to commits, PRs or pushes: no `Co-Authored-By`, session links or "Generated with" lines.
- Check current Wails docs before scaffolding. Use the latest **stable** release, not an alpha or beta. As of December 2026 that is v3 (v3.2.0). Many guides still cover v2, so check which version a guide is for.
- The safety rules in section 5 override every other requirement. If a feature conflicts with them, stop and ask.
- **Never test deletion on real user folders.** Use temporary fixture folders created by the tests.
- Do not add features outside the current phase.

## 2. Overview

### Problem
Windows drives fill up with large forgotten files, temp files, caches and developer leftovers. Existing tools either only show usage, or clean without clearly explaining what is removed.

### Goal
A fast, simple desktop app that shows what is using disk space and safely removes what isn't needed, with a clear preview before anything is deleted.

### Users
1. **Now:** the developer (Windows, Laragon, Node, Composer, Docker, WSL2)
2. **Later:** other developers and non-technical Windows users

### Non-goals
- Registry cleaning, driver updates, antivirus, "RAM boosting"
- Uninstalling programs
- Background or scheduled cleaning
- Cloud accounts or telemetry
- Paid tiers, licence keys, ads, upsells or bundled software
- macOS or Linux support
- Network drives

## 3. Tech stack

| Part | Choice |
|---|---|
| Engine | Go |
| Desktop shell | Wails (latest stable) |
| UI | React, TypeScript, Tailwind CSS |
| Built-in rules | JSON, embedded in the binary |
| Settings and logs | `%LOCALAPPDATA%\LaytzPC Cleaner\` |
| Tests | Go `testing`; Vitest for UI logic |

The engine must not import Wails or any UI code. It must be testable on its own.

### Suggested structure

```
/cmd or main.go        App entry point
/internal/scanner      Drive scanning, folder sizes
/internal/rules        Load, validate and match cleanup rules
/internal/safety       Checks and performs every deletion; the only gatekeeper
/internal/cleaner      Coordinates preview, progress and results; never deletes
/internal/logger       Cleanup history
/internal/winapi       Windows-specific calls
/rules                 Built-in JSON rules
/frontend              React UI
```

## 4. Features by phase

### Phase 1: Scan only (no deletion code at all)

- Choose a drive or folder to scan. Offer fixed local drives by default, and removable drives only if the user chooses them. Network drives are not supported.
- Live progress: files scanned, total size, current folder
- Cancel at any time and keep partial results, labelled "Incomplete scan"
- **Big Files:** sortable table with name, path, size, type and modified date
- Filters: minimum size (default 100 MB), file type, older than X days, search by name. Filters work on the finished scan, without scanning again.
- **Folders:** expandable tree sorted by size
- Actions: open in File Explorer, copy path
- List of folders that couldn't be read, without stopping the scan
- Only one copy of the app can run at a time. Opening it again brings the existing window forward.

**How sizes are counted**
- *Size* is the file's length. *Size on disk* is the space it actually uses, which can be smaller (compressed files) or slightly larger.
- Folder and drive totals use size on disk. Big Files shows size on disk, plus the file's length when the two differ noticeably.
- A file with several hard links is counted once.
- Online-only cloud files count as zero on disk and are labelled "Online only".
- Read these details from directory listings where possible (for example `FileIdExtdDirectoryInfo`), because opening every file is slow and can trigger cloud downloads.

**Done when**
- [ ] Totals match the known sizes of a test fixture folder, including hard-linked files
- [ ] Junctions and symlinks are not followed, and loops cannot occur
- [ ] OneDrive folders are listed, and scanning them downloads nothing
- [ ] Access-denied folders are reported and do not crash the scan
- [ ] Paths over 260 characters and Unicode names work
- [ ] Cancel responds within 1 second
- [ ] UI stays responsive with 500,000+ files (virtualized table, results paged from Go)
- [ ] The codebase contains no file deletion code outside tests, and an automated check enforces this

### Phase 2A: Safe cleanup (standard user)

**Categories**

| Category | Label | Default |
|---|---|---|
| User temp (`%TEMP%`), older than 24 hours | Safe | On |
| Thumbnail and DirectX shader caches | Safe | On |
| User crash dumps and error reports | Safe | On |
| Browser caches (Chrome, Edge, Firefox) | Safe | Off |
| Recycle Bin | Review first | Off |

**Flow:** Scan → Preview → Confirm → Clean → Results

- Preview shows the size, file count and full file list per category, plus a plain explanation of what it is and why it can be removed
- Cleaning can be cancelled. It stops after the current file, and Results show what was already done.
- Results show space actually freed, plus skipped files with reasons
- Big Files gets a "Move to Recycle Bin" action. Protected files stay visible, but the action is disabled and the reason is shown.
- **Exclude list:** files and folders the user never wants deleted. It applies to every file the app deletes or recycles.
- From this phase on, the automated check fails if deletion code appears outside `/internal/safety` or tests.

**Category details**
- **User temp:** `%TEMP%` can point anywhere. Refuse the category if the resolved folder is protected, or is not a recognized temp folder (the default `%LOCALAPPDATA%\Temp`, or a folder named `Temp` or `Tmp`).
- **Thumbnails:** File Explorer usually keeps some of these files locked. Skipping them is normal, not an error.
- **Browser caches:** only the folders below, in each browser profile. Everything else in a profile is off limits, including cookies, history, passwords, sessions, `Service Worker` and site storage.

  | Browser | Profiles in | Allowed folders in each profile |
  |---|---|---|
  | Chrome | `%LOCALAPPDATA%\Google\Chrome\User Data` | `Cache`, `Code Cache`, `GPUCache` |
  | Edge | `%LOCALAPPDATA%\Microsoft\Edge\User Data` | `Cache`, `Code Cache`, `GPUCache` |
  | Firefox | `%LOCALAPPDATA%\Mozilla\Firefox\Profiles` | `cache2`, `startupCache` |

  Skip the browser if it is running and tell the user to close it. Edge often keeps running in the background after its window is closed, so the message must explain that.
- **Recycle Bin:** show the item count and size per drive. Emptying it needs its own confirmation, which says this is permanent. Check the count and size again just before emptying. If they changed, stop and show the new numbers.

**Deletion method**
- Cache and temp items: permanent delete after preview and confirmation, because recycling them frees no space. The confirmation must say this.
- User-selected files: Recycle Bin only. If Windows can't recycle an item (too large, or an unsupported drive), do not delete it. Explain why instead. Some Windows recycle functions delete permanently in this case without asking, so this must be tested.
- Report recycled files as "moved to Recycle Bin", not "freed". The space returns only when the bin is emptied.

**Done when**
- [ ] Every rule in section 5 that applies to this phase has at least one automated test
- [ ] Locked and read-only files are skipped, not forced
- [ ] Nothing is deleted unless it appeared in the preview
- [ ] A file too large for the Recycle Bin is left in place, with an explanation
- [ ] Excluded files and folders are never deleted
- [ ] Every cleanup is written to the log, including one that is cancelled or crashes partway

### Phase 2B: Admin cleanup

**Categories**

| Category | Label | Default |
|---|---|---|
| Windows temp, older than 24 hours | Safe | Off |
| Windows Update download cache | Review first | Off |

- Uses the same flow as Phase 2A, through the elevated helper described in section 5
- Sizes appear only after the user accepts the admin prompt, because a standard user can't read these folders. Before that, show "Needs admin permission to check".
- **Windows Update cache:** clean only the contents of `SoftwareDistribution\Download` in the Windows folder. Skip it if an update is installing or a restart is pending. Stop the required services, clean, then restore each service to its previous state, even if cleaning fails.

**Done when**
- [ ] One admin prompt covers scan, preview and clean
- [ ] Declining the admin prompt leaves the rest of the app working
- [ ] The helper refuses unknown category IDs, raw paths, and expired or reused snapshot IDs
- [ ] The helper exits after cleaning, on cancel, after 10 idle minutes, and when the main app closes
- [ ] Services return to their previous state after success, failure and cancel

### Phase 3: Developer cleanup

All items are "Review first" and off by default.

- **`node_modules` folders**
  - Search only inside project folders the user picks. Never search a whole drive.
  - Offer a folder only when a `package.json` sits beside it.
  - Never offer anything in AppData, Program Files, or editor folders such as `.vscode` and `.cursor`. Installed apps and editor extensions have the same layout, and deleting theirs breaks them.
  - Show project name, size and last activity. Warn when there is no lockfile, because reinstalling may give different package versions.
  - Delete permanently after preview and confirmation. The preview lists folders, and each can be expanded to its files.
- **npm and Composer caches:** use the tool's own clean command (`npm cache clean --force`, `composer clear-cache`). If the tool is missing, show the category as unavailable.
- **Docker:** show usage and offer only these commands, displaying the exact command first:
  - `docker builder prune --force` (unused build cache)
  - `docker image prune --force` (untagged leftover images)

  Here `--force` only skips Docker's own prompt; the app asks for confirmation instead. **Never include containers, volumes or `docker system prune`.** Explain that Windows free space may not change, because Docker's virtual disk usually doesn't shrink by itself.
- **Old backups:** find large `.zip`, `.sql`, `.gz`, `.wpress` and `.bak` files. List only; never preselect. Files the user selects can only be moved to the Recycle Bin.

**Done when**
- [ ] A `node_modules` folder without a sibling `package.json` is never offered
- [ ] A `node_modules` folder in an installed app or editor extension is never offered
- [ ] Links inside `node_modules` (used by pnpm and npm workspaces) are removed without touching what they point to
- [ ] Laragon `www` source files and database data folders are never offered. In `www`, only `node_modules` folders and listed backups can be.
- [ ] Missing tools (npm, Composer, Docker) are handled cleanly, as is Docker when it isn't running

### Phase 4: Polish

- First-run screen explaining what the app does and does not delete
- Cleanup history screen
- Light and dark mode, following Windows
- Full keyboard navigation and clear focus states
- Size labels never rely on color alone

**Done when**
- [ ] Scan, preview and clean can be completed using only the keyboard
- [ ] Text contrast meets WCAG AA in light and dark mode
- [ ] The app follows a Windows theme change without a restart
- [ ] History matches the log, including skipped files and reasons

### Phase 5: Public release (do not start without approval)

- Installer and portable build
- Code signing
- Opt-in update check with signed updates
- Testing on clean Windows 10 22H2 and Windows 11 virtual machines
- README, privacy statement, license

**Done when**
- [ ] The installer and portable build both work on clean virtual machines
- [ ] All executables, including the elevated helper, are signed. One exception, approved on 24 December 2026: the first release, 0.1.0, may be an unsigned pre-release that is clearly marked "not signed", because SignPath only accepts projects that already have a release
- [ ] An update with a missing or invalid signature is refused
- [ ] No update check happens unless the user turned it on
- [ ] Uninstalling removes the app and asks before removing settings and logs

### Later ideas
Duplicate finder, treemap view, low-disk notifications, Filipino translation.

## 5. Safety rules (non-negotiable)

1. **Allowlist only.** Automatic cleanup works only inside locations defined by built-in rules. The one addition is `node_modules` folders inside project folders the user picked.
2. **Protected paths.** These apply to every delete action, including files the user selects.

   **Never delete the folder itself** (approved items inside it are allowed):
   - Drive roots and user profile roots
   - Desktop, Documents, Downloads, Pictures, Music, Videos, AppData and OneDrive folders
   - The base folder of any cleanup rule

   **Never delete the folder or anything inside it:**
   - The Windows folder, except the specific approved cleanup folders
   - `Program Files`, `Program Files (x86)`, `ProgramData`
   - `System Volume Information`, boot and recovery folders
   - Browser profiles, except the cache folders listed in Phase 2A
   - Database data folders, including Laragon's
   - The app's own files, except its own logs older than 30 days

   **Never delete these files:**
   - `pagefile.sys`, `hiberfil.sys`, `swapfile.sys`
   - Docker and WSL virtual disks (`.vhdx`)

   Resolve the real Windows folder locations; never assume `C:`.
3. **One gatekeeper.** All deletion goes through `/internal/safety`, which both checks and deletes. No other package may delete files. Four actions can't be checked file by file: npm cache clean, Composer cache clear, the two Docker commands, and emptying the Recycle Bin. For these only:
   - `/internal/safety` still starts them, from a fixed built-in list
   - External tools run by full path, and the exact command is shown first
   - The preview shows an estimated size instead of a file list, and says so
4. **Resolve before checking.** Normalize each path to its real location before checking it. Compare whole path segments, not string prefixes (`C:\Temp2` is not inside `C:\Temp`).
5. **Never follow links** (symlinks, junctions or mount points) when scanning or deleting. Skip them, except inside an approved `node_modules` folder, where the link itself may be removed but never its target. Cloud files also use reparse points but are not links: list them, following rule 8. Skip any unknown type when deleting.
6. **Re-check and delete through one handle.** Open the item without following links. On that open handle, check the file ID, real path, size and modified date against the preview, then delete using the **same handle**. Skip the file if anything changed. Checking a path and then deleting by path is not allowed, because a folder can be swapped for a junction in between. Remove a folder only if it is empty.
7. **Preview and confirm always.** There is no one-click clean without a preview.
8. **Cloud files.** Never trigger a download of online-only OneDrive files, and never offer them for deletion. Read only their listing details. Before recycling a synced file that is on this PC, warn that it will also be removed from the cloud and other devices.
9. **Fail closed.** If a path, variable or rule is missing, empty or unclear, skip it and log it.
10. **No force.** Do not kill processes, take ownership or change permissions or attributes to delete something. Skip read-only files. Do not use Go's `os.Remove` or `os.RemoveAll` for cleanup, because on Windows they delete read-only files. The only exception is stopping and restoring the services needed for the Windows Update cache.

### Admin rights
- The app runs as a standard user.
- Ask for elevation only when the user starts an admin category.
- Use a short-lived elevated helper. It accepts only **built-in category IDs**, **snapshot IDs** and the exclude list (which can only reduce what is deleted). It never accepts paths to delete.
- The helper scans the category itself, keeps its own file list, and returns that list with a snapshot ID for the preview. Cleaning accepts only that ID, once.
- The helper repeats all safety checks itself.
- The helper finds system folders by asking Windows, never from environment variables, which a standard user can change.
- Only the app instance that started the helper can talk to it.

## 6. Rule format

```json
{
  "schemaVersion": 1,
  "id": "user-temp",
  "category": "user-temp",
  "name": "Temporary files",
  "description": "Leftover files from apps. Apps recreate what they need.",
  "locations": [
    {
      "basePath": "%TEMP%",
      "include": ["**/*"],
      "exclude": []
    }
  ],
  "minAgeHours": 24,
  "risk": "safe",
  "requiresAdmin": false,
  "defaultEnabled": true,
  "skipIfRunning": []
}
```

- Validate all rules at startup. Disable invalid ones and log the reason.
- Use environment variables or Windows known folders. Never hardcode a username or drive letter. Admin rules must use known folders only.
- `category` groups rules shown as one card, such as thumbnail and shader caches.
- `include` and `exclude` are relative to `basePath` and ignore case. `*` matches within one folder and `**` matches any depth. `exclude` always wins. Reject patterns containing `..` or an absolute path.
- `minAgeHours` uses the **later** of the created and modified dates. Freshly extracted files often keep an old modified date.
- `risk` is `safe` or `review`, shown as the two labels in section 7.

## 7. Screens

1. **Home:** drives with used and free space, "Scan" and "Clean up" buttons ("Clean up" is hidden until Phase 2A). Each scanned drive is a menu item that opens, one at a time, to Big Files, Folders and Clean Up, which only cover that drive.
2. **Big Files:** filters and table
3. **Folders:** size tree
4. **Clean Up:** category cards with size, label and explanation (Phase 2A; admin categories in Phase 2B)
5. **Preview / Results** (Phase 2A)
6. **Settings:** exclude list (Phase 2A)
7. **Developer** (Phase 3)
8. **History** (Phase 4)

### Wording
- Plain language: "Temporary files left by apps", not "TEMP artifacts"
- Only two labels: **Safe** and **Review first**
- No scare tactics, fake problem counts or "your PC is at risk" messages
- Errors say what happened and what to do next

## 8. Non-functional requirements

- **Performance targets:** 500,000 files on an SSD in under 60 seconds; memory under 500 MB for the app process, with WebView2 reported separately. Measure a first scan after a restart and a repeat scan, with antivirus on. Report actual results for both, including the file count and PC used.
- **Privacy:** the app makes no network requests in Phases 1–4, and from Phase 5 only for the update check, if the user turned it on. No telemetry. WebView2 and external tools such as npm are separate software and may make their own; turn this off where they allow it.
- **Logs:** local only, with date, category, path, size and result. Write each entry as its deletion happens, so a crash still leaves a record. Keep 30 days. Logs contain file paths, which can be personal, so the privacy statement must mention this.
- **Reliability:** one bad file or folder must never stop a scan or cleanup.

## 9. Required safety tests

The number in brackets is the section 5 rule being tested.

**Paths and links**
- A path outside every built-in rule is refused for automatic cleanup [1]
- Every protected path is refused, including for user-selected files [2]
- Files in `%TEMP%` can be cleaned even though it is inside the user profile [2]
- Docker, WSL and Laragon database files are refused in Big Files [2]
- Path traversal using `..` [4]
- Similar prefixes (`C:\Temp` and `C:\Temp2`) [4]
- Mixed case, trailing dots or spaces, and 8.3 short names [4]
- Folder path over 260 characters [4]
- Junction inside a temp folder pointing to a folder outside it: the outside files survive [5]
- Link inside `node_modules`: the link is removed and its target survives [5]
- `node_modules` in an editor extension or installed app is never offered [1]

**Changes between preview and deletion**
- File replaced or modified: skipped [6]
- Folder swapped for a junction: the outside files survive [6]
- File added after the preview: not deleted [7]
- Cleaning without a confirmed preview is refused [7]
- Recycle Bin contents changed: emptying stops [7]

**Skipping and failing safely**
- Online-only cloud file: not downloaded by a scan and never offered [8]
- Synced file on this PC: the cloud warning appears before recycling [8]
- Empty or missing environment variable [9]
- `%TEMP%` set to a drive root, profile root or project folder: the category is refused [9]
- Invalid rule: disabled and logged [9]
- Locked file: skipped [10]
- Read-only file: skipped and still read-only afterwards [10]
- Recently created file with an old modified date: kept (section 6)
- File too large for the Recycle Bin: left in place (Phase 2A)
- Hard-linked files: counted once (Phase 1)

**Gatekeeper and helper**
- The automated check finds deletion code placed outside `/internal/safety` [3]
- Only commands on the fixed list can run [3]
- Helper refuses unknown category IDs, raw paths, and expired or reused snapshot IDs (Admin rights)
- Helper ignores changed environment variables such as `%windir%` (Admin rights)

## 10. Success criteria

- One month of personal use with no unwanted deletions
- A non-technical person can scan, preview and clean without help
- Space reported as freed closely matches the actual change in free disk space (Docker is excluded, as explained in Phase 3)

## 11. Open questions

- ~~Open source or closed source?~~ Decided on 24 December 2026: open source under the MIT license, with releases on GitHub.
- ~~Which code signing certificate?~~ Decided on 24 December 2026: SignPath Foundation. The steps are in `docs/releasing.md`.
