# Tasks: LaytzPC Cleaner

Based on [PRD.md](PRD.md). If the two disagree, the PRD wins. `§` numbers refer to PRD sections, and `rule N` means a safety rule in §5.

**How to use this list**
- Work from top to bottom, one phase at a time. Later tasks rely on earlier ones.
- Tick a task only when its **Check** passes.
- Each phase ends with a gate: show the test results, then stop and wait for approval.
- Never test deletion on real user folders. Automated tests use temporary fixture folders. Manual cleanup checks use a virtual machine.

| Phase | Branch | Result |
|---|---|---|
| 0. Setup | `main` | Repo and approved Phase 1 plan |
| 1. Scan only | `phase-1-scanner` | See what uses disk space |
| 2A. Safe cleanup | `phase-2a-cleanup` | Clean user files, recycle big files |
| 2B. Admin cleanup | `phase-2b-admin` | Clean Windows temp and update cache |
| 3. Developer cleanup | `phase-3-developer` | `node_modules`, package caches, Docker, backups |
| 4. Polish | `phase-4-polish` | First run, history, themes, keyboard |
| 5. Public release | `phase-5-release` | Signed installer and portable build |

---

## Phase 0: Setup

- [x] **0.1 Create the repo.** Run `git init` with `main` as the branch. Add a `.gitignore` for Go, Node and build output. Commit it with `PRD.md` and `TASKS.md`.
  - Check: `git status` is clean, and the commit has no AI attribution.
- [x] **0.2 Check the Wails docs.** Confirm the latest stable release, its required Go and Node versions, and how to install its CLI.
  - Check: the exact version to use is written in the Phase 1 plan.
- [x] **0.3 Write the Phase 1 plan.** Keep it short and list any open questions.
  - Check: the plan is approved before any code is written.

---

## Phase 1: Scan only

No deletion code at all in this phase.

### Foundation
- [x] **1.1 Scaffold the app** with Wails, React, TypeScript and Tailwind CSS, using the folders in §3. Keep the app name in one constant.
  - Check: the app builds and opens a window with the correct name.
- [x] **1.2 Set up tests and automated checks.** Go tests, Vitest, a check that the engine imports no Wails or UI code, and a check that fails if deletion code exists outside tests.
  - Check: one command runs everything. Adding a deletion call or a Wails import to the engine on purpose makes it fail.
- [x] **1.3 Build test fixture helpers** that create temporary folders with known sizes, junctions, symlinks, hard links, long paths, Unicode names and an access-denied folder.
  - Check: the helpers clean up after themselves and never write outside the test's temporary folder.

### Scanner engine
- [x] **1.4 List drives** with type, used space and free space. Mark each as fixed, removable or network.
  - Check: fixed drives are offered by default, removable drives only on request, and network drives are refused.
- [x] **1.5 Read folder listings** through `/internal/winapi`: length, size on disk, dates, attributes, file ID and link type, without opening each file.
  - Check: works with paths over 260 characters and Unicode names.
- [x] **1.6 Handle links and cloud files.** Don't follow symlinks, junctions or mount points. List cloud files from their listing details only. *(rules 5, 8)*
  - Check: a junction loop ends. A simulated online-only file is listed, counts as zero on disk and is never opened.
- [x] **1.7 Scan a whole folder tree** in parallel, adding up size on disk and counting hard-linked files once.
  - Check: totals match the fixture exactly, including its hard-linked files.
- [x] **1.8 Record unreadable folders** and carry on.
  - Check: an access-denied folder appears in the error list and the scan finishes.
- [x] **1.9 Add progress and cancel.** Report files scanned, total size and current folder. Cancelling keeps partial results.
  - Check: cancel responds within 1 second, and the results are marked incomplete.
- [x] **1.10 Add result queries:** sorting, filters (minimum size, type, age, name) and paging, without scanning again.
  - Check: each filter works alone and combined, with a default minimum of 100 MB.

### User interface
- [x] **1.11 Connect the engine to the UI** with a thin Wails layer for scan, cancel, progress and result pages.
  - Check: the UI never receives the full file list at once.
- [x] **1.12 Home screen:** drives with used and free space, a folder picker and "Scan". Don't show "Clean up" yet.
- [x] **1.13 Scan progress view** with a Cancel button and the "Incomplete scan" label.
- [x] **1.14 Big Files screen:** virtualized, sortable table with filters. Show size on disk, plus the file's length when they differ noticeably. Label online-only files.
- [x] **1.15 Folders screen:** expandable tree sorted by size.
- [x] **1.16 File actions:** open in File Explorer and copy path.
  - Check: both work with spaces, commas, `&` and Unicode in the path.
- [x] **1.17 Unreadable folders list,** in plain language.
- [x] **1.18 Allow only one running copy.**
  - Check: opening the app again brings the existing window forward.

### Phase 1 gate
- [ ] **1.19 Measure performance** with 500,000+ files on an SSD, antivirus on: once after a restart and once repeated. Targets are under 60 seconds and under 500 MB.
  - Check: the real results, file count and PC are reported, even if a target is missed.
  - Status: repeat scans measured, see [results](docs/phase-1-results.md). The scan after a restart is still to do.
- [ ] **1.20 Try it on real folders** (scan only), including OneDrive.
  - Check: the UI stays responsive, and OneDrive downloads nothing.
  - Status: real drives done. OneDrive still needs a check on a PC with online-only files.
- [x] **1.21 Go through every Phase 1 "Done when" item** in §4, show the results and **stop for approval**.

---

## Phase 2A: Safe cleanup (standard user)

Build and test the safety layer before anything that uses it.

### Safety layer
- [x] **2A.1 Resolve and compare paths.** Resolve each path to its real location and compare whole segments. *(rule 4)*
  - Check: tests cover `..`, `C:\Temp` against `C:\Temp2`, mixed case, trailing dots and spaces, 8.3 short names and long paths.
- [x] **2A.2 Add protected paths:** the three lists in §5, using the real Windows folder locations. *(rule 2)*
  - Check: every protected path is refused, including Docker, WSL and database files. A file in `%TEMP%` is allowed.
- [x] **2A.3 Delete through one handle.** Open without following links, check file ID, path, size and date, then delete with the same handle. Don't use `os.Remove` or `os.RemoveAll`. *(rules 5, 6, 10)*
  - Check: replaced, modified, locked and read-only files are skipped, and read-only files stay read-only. Outside files survive both a junction in the temp folder and a folder swapped for a junction.
- [x] **2A.4 Remove empty folders only,** and never a rule's base folder.
  - Check: a folder that still holds a skipped or new file stays.
- [x] **2A.5 Move files to the Recycle Bin,** never deleting permanently instead.
  - Check: a file too large to recycle, or on an unsupported drive, stays in place with a reason.
- [x] **2A.6 Tighten the automated check** so deletion code is allowed only in `/internal/safety` and tests. *(rule 3)*
  - Check: deletion code placed in `/internal/cleaner` on purpose makes it fail.

### Rules, settings and log
- [x] **2A.7 Load and validate rules** in the §6 format. Disable invalid ones and log why. *(rule 9)*
  - Check: tests cover missing fields, unknown schema versions, `..`, absolute patterns, and empty or missing environment variables.
- [x] **2A.8 Match files to rules** using include, exclude and minimum age.
  - Check: exclude always wins. A recently created file with an old modified date is kept. A path outside every rule is refused. *(rule 1)*
- [x] **2A.9 Save settings and the exclude list,** and apply it in `/internal/safety`.
  - Check: excluded files and folders are never deleted or recycled. If the settings file is damaged, cleanup is blocked with a clear message.
- [x] **2A.10 Write the cleanup log** as each deletion happens. Remove the app's logs after 30 days, through `/internal/safety`.
  - Check: stopping the app partway leaves a readable log. Only the app's own old logs are removed.

### Categories
- [x] **2A.11 User temp,** older than 24 hours.
  - Check: the category is refused if `%TEMP%` is a drive root, profile root, project folder or unrecognized folder. *(rule 9)*
- [x] **2A.12 Thumbnail and DirectX shader caches.**
  - Check: locked thumbnail files are shown as a normal skip, not an error.
- [x] **2A.13 User crash dumps and error reports.**
- [x] **2A.14 Browser caches.** First confirm the folder names in §4 against current Chrome, Edge and Firefox installs. Skip running browsers, and explain that Edge may still run in the background.
  - Check: in a sample profile, only the allowed folders are matched. Cookies, history, passwords, sessions, `Service Worker` and site storage are never matched.
- [x] **2A.15 Recycle Bin:** item count and size per drive, with its own permanent-delete confirmation.
  - Check: if the contents changed since the preview, emptying stops and shows the new numbers. Tests use a fake bin, never the real one.

### Cleanup flow
- [x] **2A.16 Build the preview:** a fixed list of files per category, with size, count and explanation. *(rule 7)*
  - Check: cleaning without a confirmed preview is refused, and a file added after the preview is not deleted.
- [x] **2A.17 Run the cleanup** with progress, cancel and a reason for each skipped file.
  - Check: cancel stops after the current file, and one bad file never stops the rest.
- [x] **2A.18 Report results.** Keep "freed" and "moved to Recycle Bin" separate.
  - Check: the freed amount closely matches the real change in free space.

### User interface
- [x] **2A.19 Clean Up screen:** category cards with size, label, explanation and the defaults in §4. Show "Clean up" on Home.
- [x] **2A.20 Preview, confirm and results screens.** Page the full file list. The confirmation says that deletion is permanent.
- [x] **2A.21 "Move to Recycle Bin" in Big Files.** Disable it for protected and online-only files, with the reason. Warn that recycling a synced file also removes it from the cloud and other devices. *(rule 8)*
- [x] **2A.22 Settings screen** with the exclude list.

### Phase 2A gate
- [ ] **2A.23 Run the full flow in a virtual machine,** not on real user folders.
  - Status: a script ran it in Windows Sandbox on 24 December 2026, with the real Recycle Bin, and it passed (`docs/phase-5-results.md`). Waiting for your own look.
- [x] **2A.24 Review the safety tests.** Confirm that every §5 rule used in this phase has a passing test from §9.
- [ ] **2A.25 Go through every Phase 2A "Done when" item,** show the results and **stop for approval**.
  - Status: results are in `docs/phase-2a-results.md`. Tick this after 2A.23 and your review.

---

## Phase 2B: Admin cleanup

- [x] **2B.1 Plan the elevated helper:** how it starts, how the app talks to it, and what each message contains.
  - Check: the design is approved before coding. No message can carry a path to delete.
- [x] **2B.2 Build the helper's connection.** Only the app instance that started it can connect.
  - Check: other processes, unknown category IDs and raw paths are refused.
- [x] **2B.3 Scan inside the helper** and return the file list with a snapshot ID. Find system folders by asking Windows.
  - Check: changing `%windir%` or `%TEMP%` has no effect on the helper.
- [x] **2B.4 Clean by snapshot ID,** once only, repeating every safety check and applying the exclude list.
  - Check: expired and reused IDs are refused. The junction-swap test also passes through the helper.
- [x] **2B.5 Close the helper** after cleaning, on cancel, after 10 idle minutes, and when the main app closes or crashes.
  - Check: no helper process is left running in any of these cases.
- [x] **2B.6 Windows temp category,** older than 24 hours.
- [x] **2B.7 Manage Windows services:** record each one's state, stop it, then restore it.
  - Check: with a fake service manager, the state is restored after success, failure and cancel. Services that were already stopped stay stopped.
- [x] **2B.8 Windows Update cache category.** Clean only the contents of `SoftwareDistribution\Download`.
  - Check: it is skipped if an update is installing or a restart is pending.
- [x] **2B.9 Admin cards in the UI.** Show "Needs admin permission to check" until the prompt is accepted.
  - Check: declining the prompt shows a clear message, and everything else keeps working.

### Phase 2B gate
- [ ] **2B.10 Test in a virtual machine:** accept and decline the prompt, cancel partway, and close the app during cleaning. Then confirm that Windows Update still works.
  - Status: waiting for you. The steps are in `docs/phase-2b-results.md`.
- [x] **2B.11 Do a security review of the helper** and fix what it finds.
- [ ] **2B.12 Go through every Phase 2B "Done when" item,** show the results and **stop for approval**.
  - Status: results are in `docs/phase-2b-results.md`. Tick this after 2B.10 and your review.

---

## Phase 3: Developer cleanup

Everything is "Review first" and off by default.

### node_modules
- [x] **3.1 Let the user pick project folders** and save them in settings.
  - Check: drive roots, AppData, Program Files and editor folders are refused.
- [x] **3.2 Find `node_modules` folders** inside picked folders, with project name, size, last activity and a warning when there is no lockfile.
  - Check: never offered without a sibling `package.json`, or when it belongs to an editor extension or installed app. *(rule 1)*
- [x] **3.3 Delete `node_modules` permanently** through the normal preview and confirmation.
  - Check: links from pnpm and npm workspaces are removed while their targets survive. *(rule 5)* If files are skipped, the folder is reported as partly removed.

### External tools
- [x] **3.4 Build the fixed command list** in `/internal/safety`. First confirm each command in the tool's current docs. Run tools by full path and show the exact command first. *(rule 3)*
  - Check: any command not on the list is refused. Tests use fake tools.
- [x] **3.5 npm and Composer caches,** with estimated sizes.
  - Check: a missing tool shows as unavailable, and a failed command shows a clear error.
- [x] **3.6 Docker usage, build cache and untagged images.** Explain that Windows free space may not change.
  - Check: works when Docker is missing or not running. Containers, volumes and `system prune` can never be used.

### Backups and UI
- [x] **3.7 Old backups list:** large `.zip`, `.sql`, `.gz`, `.wpress` and `.bak` files. Nothing is preselected, and files can only be recycled.
- [x] **3.8 Protect Laragon.**
  - Check: in a sample Laragon folder, `www` source files and database data are never offered. Only `node_modules` and listed backups are.
- [x] **3.9 Developer screen** for all of the above.

### Phase 3 gate
- [x] **3.10 Test with sample npm, pnpm, workspace and Laragon projects** in temporary folders.
- [ ] **3.11 Go through every Phase 3 "Done when" item,** show the results and **stop for approval**.
  - Status: results are in `docs/phase-3-results.md`. Tick this after your review.

---

## Phase 4: Polish

- [x] **4.1 First-run screen:** what the app does and does not delete.
  - Check: it appears once.
- [x] **4.2 History screen** built from the log.
  - Check: it matches the log, including skipped files and reasons.
- [x] **4.3 Light and dark mode,** following Windows.
  - Check: it changes without a restart, and text contrast meets WCAG AA in both.
  - Status: tested with a simulated theme change. Switch Windows itself once to confirm.
- [x] **4.4 Keyboard navigation and focus states** on every screen, including the table and folder tree.
  - Check: scan, preview and clean can be done with the keyboard only.
- [x] **4.5 Size labels** that never rely on color alone.
- [x] **4.6 Wording review** against §7: plain language, only two labels, no scare tactics, and errors that say what to do next.

### Phase 4 gate
- [ ] **4.7 Ask a non-technical person to scan, preview and clean without help,** in a virtual machine or on test data. Fix what confuses them.
- [ ] **4.8 Go through every Phase 4 "Done when" item,** show the results and **stop for approval**.
  - Status: results so far are in `docs/phase-4-results.md`. Tick this after 4.7 and your review.
- [ ] **4.9 Use it personally for one month.** Record any unwanted deletion or wrong size (§10).

---

## Phase 5: Public release

**Do not start without approval.**

- [x] **5.1 Decide open or closed source,** then choose the license (§11).
- [ ] **5.2 Get a code signing certificate.**
  - Status: SignPath Foundation was chosen. The build is ready for it. Next: `docs/releasing.md`.
- [x] **5.3 Build the installer and portable versions.**
  - Check: uninstalling removes the app and asks before removing settings and logs.
- [ ] **5.4 Sign every executable,** including the elevated helper.
- [x] **5.5 Add the update check,** off by default, with signed updates.
  - Check: there are no update requests unless it is turned on. Missing and invalid signatures are refused.
- [x] **5.6 Write the README and privacy statement.** Mention that logs contain file paths.
- [ ] **5.7 Test on clean Windows 10 22H2 and Windows 11 virtual machines,** including a PC without WebView2.

### Phase 5 gate
- [ ] **5.8 Run the full test suite on the signed build.**
- [ ] **5.9 Go through every Phase 5 "Done when" item,** show the results and **get approval before publishing**.
