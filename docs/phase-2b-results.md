# Phase 2B results: Admin cleanup

Tested on 24 December 2026 on Windows 11 Pro (build 26300). **The helper has never run as admin yet.** Every test ran as a standard user, on a pretend Windows folder with pretend services.

## "Done when" list

| Item | Result |
|---|---|
| One admin prompt covers scan, preview and clean | Pass with a pretend prompt. The real prompt is untested |
| Declining leaves the rest of the app working | Pass with a pretend prompt |
| Helper refuses unknown categories, raw paths, and expired or reused snapshots | Pass |
| Helper closes after cleaning, on cancel, after 10 idle minutes, and when the app closes | Pass, also when a separate app process is killed. The idle test uses a shorter time |
| Services return to their previous state after success, failure and cancel | Pass with pretend services |

## Security review

I reviewed the helper myself, as agreed. This isn't an independent review.

**Found and fixed**

| Finding | Fix |
|---|---|
| A cancel sent right after "clean" could be missed, so the cleanup went on | The cancel is now tied to the request before the work starts |
| An app that hangs could keep the update services stopped for as long as it hangs | The helper gives up after 1 minute, restores services and closes |
| Cancelling while the admin prompt was open did nothing | It now stops as soon as the prompt is answered |

**Checked, no problem found**

- No message can name something to delete, and unknown fields end the connection
- The helper writes no files, so a link planted in the log folder can't redirect it
- The app can't borrow the helper's admin rights through the pipe
- Another program can't take over the pipe name, connect in the helper's place, or pose as the app
- Files swapped between preview and cleanup are left alone, also through the helper
- Changed environment variables have no effect

**Still open** (explained in `phase-2b-helper-design.md`)

- The helper isn't signed, and its folder may be writable by other programs. Fixed in Phase 5.
- If someone else's admin account is used at the prompt, Windows may not let the helper identify the app. It then closes and nothing is cleaned.

## What you need to test (task 2B.10)

In a virtual machine, as a standard user:

1. Build with `wails3 task build`. Copy `laytzpc-cleaner.exe` and `laytzpc-cleaner-helper.exe` into one folder.
2. Open **Clean up** and choose **Give permission and check**. Decline once, then accept.
3. Preview and clean both categories.
4. Run it again and cancel partway. Run it once more and close the app while it cleans.
5. After each run, check in Task Manager that `laytzpc-cleaner-helper.exe` is gone, and that Windows Update still finds updates.
