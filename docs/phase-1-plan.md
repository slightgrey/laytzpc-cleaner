# Phase 1 plan: Scan only

Covers tasks 1.1–1.21 in [TASKS.md](../TASKS.md). This phase contains no deletion code.

## Confirmed versions

| Tool | Needed | On this PC |
|---|---|---|
| Wails | v3.2.0, the latest stable release (23 December 2026) | Not installed |
| Go | 1.26 or later, required by Wails v3.2.0 | 1.27.4 |
| Node / npm | Listed as optional by Wails; needed for our React UI | 22.22.0 / 10.9.4 |
| WebView2 | Required to show the UI | 159.0.4402.78 |

Install the Wails CLI, then check the setup:

```
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
wails3 doctor
```

Pin Wails to v3.2.0 rather than `@latest`, so the build doesn't change unexpectedly.

## Main design choices

**Reading folders.** Ask Windows for a whole folder listing at once (`GetFileInformationByHandleEx` with `FileIdExtdDirectoryInfo`). It should return names, sizes, size on disk, dates, link type and file ID without opening each file. Drives that don't support it use a simpler listing. The exFAT USB drive on this PC is a good test for that.

**Scanning.** A limited pool of workers reads folders in parallel. Links are recorded but never entered, so loops can't happen. Each file ID is counted once, which handles hard links. Cancel is checked between listing chunks.

**Memory.** Keep results in Go as compact records: a name plus a reference to its parent folder, not a full path per file. The UI asks for one page at a time.

**UI connection.** One thin Wails service offers: list drives, start scan, cancel, get a page of files, get a folder's children, open in File Explorer. Progress is sent as an event a few times per second, not per file.

**Long lists.** Use TanStack Virtual (`@tanstack/react-virtual`) so only visible rows are drawn. This is the only UI library planned beyond the PRD's stack.

**Open in File Explorer.** Use the Windows function that selects a file, not a command line. This avoids problems with commas, `&` and quotes in names.

**No-deletion check.** A Go test reads the source and fails on known ways to delete, rename or overwrite files, and on running other programs. It is a safety net, not proof, so the Phase 1 review also checks for this by hand.

## Order of work

| Step | Tasks | You can see |
|---|---|---|
| 1. Foundation | 1.1–1.3 | An empty app window, and one command that runs all tests |
| 2. Scanner | 1.4–1.9 | Test results only |
| 3. Queries | 1.10 | Test results only |
| 4. UI | 1.11–1.18 | The working app |
| 5. Gate | 1.19–1.21 | Measured speed and memory, and the "Done when" results |

Task 1.5 is the riskiest, because speed, accuracy and OneDrive safety all depend on that listing method. It gets proven on test folders first. If it doesn't return what we need, work stops there and the plan is revised.

## Testing

- **Automated:** temporary folders created by the tests, including junctions, hard links, long paths and an access-denied folder. Symlink tests are skipped, with a visible message, if Windows doesn't allow creating symlinks; junctions don't need special permission.
- **Cloud files:** a simulated online-only file in the automated tests, plus one scan of a real OneDrive folder at the gate.
- **Speed:** a folder of 500,000 small generated files on an SSD, scanned after a restart and again straight away. You'll need to restart the PC for this.

## Assumptions

- The Go module is named `laytzpc-cleaner`. It can be renamed if the repo is published.
- Scan results are kept in memory only and are gone when the app closes.
- The app uses the default Wails icon for now.

## Open questions

None that block Phase 1.
