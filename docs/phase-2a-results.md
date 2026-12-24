# Phase 2A results: Safe cleanup

Tested on 24 December 2026 on Windows 11 Pro (build 26300). No real user files were deleted or recycled: every test used temporary folders and a pretend Recycle Bin.

## "Done when" list

| Item | Result |
|---|---|
| Every section 5 rule in this phase has an automated test | Pass, see below |
| Locked and read-only files are skipped, not forced | Pass |
| Nothing is deleted unless it was in the preview | Pass |
| A file too large for the Recycle Bin is left in place, with an explanation | Pass, but only up to the last step before moving. See "Not tested" |
| Excluded files and folders are never deleted | Pass |
| Every cleanup is logged, including cancelled or crashed ones | Pass. Each line is written before the next file is touched |

Reported space matches the drive: 601.8 MB reported, and free space grew by 601.8 MB.

The full flow (check, preview, confirm, clean, results, exclude, recycle) was also run in the real window with 1,500 test files.

## Which test covers which rule

| Rule | Tests |
|---|---|
| 1 Allowlist | `TestOnlyTheRuleScopeIsAllowed`, `TestMatch`, `TestBrowserCaches` |
| 2 Protected paths | `TestProtectedPaths`, `TestThisPCIsProtected`, `TestDatabaseFolders` |
| 3 One gatekeeper | `TestNoDeletionCode`, `TestTheCheckFindsDeletionCode` |
| 4 Resolve first | `TestResolve`, `TestInside`, `TestDeletesLongPaths` |
| 5 Never follow links | `TestLinksAreSkipped`, `TestLinksAreNotFollowed`, `TestFolderSwappedForJunction` |
| 6 Check and delete through one handle | `TestChangedFilesAreSkipped`, `TestFolderSwappedForJunction`, `TestFoldersCannotBeSwappedDuringRecycle` |
| 7 Preview and confirm | `TestOnlyThePreviewIsDeleted`, `TestCleaningNeedsAConfirmedPreview`, `TestEmptyBinOnlyIfUnchanged` |
| 8 Cloud files | `TestOnlineOnlyFilesAreSkipped`, `TestSyncedFilesGetAWarning` |
| 9 Fail closed | `TestNothingRunsWhenSomethingIsUnclear`, `TestMissingVariables`, `TestInvalidRulesAreDisabled`, `TestDamagedSettingsBlockCleanup` |
| 10 No force | `TestLockedAndReadOnlyFilesAreSkipped` |

## One exception to review: rule 6 and the Recycle Bin

Rule 6 says to check and delete through the same handle. Windows can only recycle **by path**, so recycling can't follow that to the letter. Instead, the checked file stays open during the move. Windows doesn't allow any parent folder to be swapped while it is open (tested), and the same handle then confirms that the file landed in the Recycle Bin.

## Not tested

- **A real move to the Recycle Bin, and really emptying it.** The Windows code was run up to the point where Windows asks for permission to move the file, and was stopped there. Try both in the virtual machine (task 2A.23).
- **Real synced or online-only files.** OneDrive on this PC holds only one local file.
- **Firefox's `startupCache` folder** isn't confirmed against a real install. Firefox isn't installed here.
