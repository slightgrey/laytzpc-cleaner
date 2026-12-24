# Phase 4 results: Polish (tasks 4.1 to 4.6)

Tested on 24 December 2026 on Windows 11 Pro (build 26300), in the real app window with sample files in a temporary folder. The Phase 4 gate (4.7 to 4.9) is still open.

## "Done when" list

| Item | Result |
|---|---|
| Scan, preview and clean using only the keyboard | Pass. A script did all three without a mouse, and every stop showed a focus ring |
| Text contrast meets WCAG AA in light and dark mode | Pass. `contrast.test.ts` checks the text and background colors in both themes |
| The app follows a Windows theme change without a restart | Pass with a simulated change. The app starts in the theme Windows uses. Switching Windows itself is still to be tested |
| History matches the log, including skipped files and reasons | Pass. A test compares history with the results screen |

## What was added

- **First-run screen:** what the app can remove and what it leaves alone. It appears once.
- **History:** every cleanup of the last 30 days, with removed files, items left in place and the reasons. A cleanup that has no end in the log, such as after a crash, is marked as such.
- **One menu for each drive**, added after your first test. A drive appears in the sidebar when its scan ends, and one drive is open at a time. Big files, Folders and Clean up only cover that drive. Clean up only shows what the drive can have.
- **Dark mode** that follows Windows.
- **Keyboard use:**
  - In Big files, the arrow keys, Page Up, Page Down, Home and End move between rows. Space selects a file. Left and right reach the buttons in a row.
  - In Folders, right opens a folder, and left closes it or goes to its parent.
  - Escape cancels a question, and the focus returns to the button that opened it.
- **Sizes** are always written as text. The bars only repeat them.
- **Wording:** more errors now say what to do next. The app no longer says that you see "every file" first, because the Recycle Bin and the tool caches only give totals.

## Log format

Each line now also has `items` (how many files it stands for) and `freed`. Freed can be less than the size, for example when a file has two names. History needs both to show the same numbers as the results screen.

## What you can test

1. Switch Windows between light and dark in **Settings > Personalization > Colors** while the app is open.
2. Put the mouse aside and do a scan and a cleanup.
3. Task 4.7: ask someone who isn't technical to scan, preview and clean without help, in a virtual machine or on test data.
