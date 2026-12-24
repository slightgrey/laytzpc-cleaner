# Phase 5 results: Public release (in progress)

Tested on 24 December 2026. **Not ready to publish:** SignPath hasn't accepted the project yet, and Windows 10 hasn't been tested.

## "Done when" list

| Item | Result |
|---|---|
| Installer and portable build work on clean virtual machines | Pass in Windows Sandbox (Windows 11, build 26100). **Windows 10 22H2 is open** |
| All executables, including the helper, are signed | **Open.** Signing works with a throwaway certificate: app, helper, installer and uninstaller. Since then, signing moved to SignPath and GitHub, which can only be tested after they accept the project |
| An update with a missing or invalid signature is refused | Pass. Tests cover 9 kinds of bad descriptions and 4 kinds of bad downloads |
| No update check unless the user turned it on | Pass. Tests count the requests, and a check of the source finds network code anywhere else |
| Uninstalling removes the app and asks before removing settings and logs | Pass, for both answers. "No" is the default |

## What was added

- **Installer** (5 MB) that always uses Program Files. It refuses to replace the app while it is open.
- **Uninstaller** that removes only its own files, by name. Installer tools normally delete the whole folder, which is risky if anything else is in it. The app's own safety code removes the settings, so links are never followed.
- **Portable zip** (7 MB).
- **Update check**, off by default. See `releasing.md` for how it is checked.
- **A clear message if WebView2 is missing.** Before, the window stayed empty.
- **Release build on GitHub**, with signing by SignPath in two rounds. The private update key stays on your PC.
- **An icon.** The app still had the logo of Wails, the toolkit it is built with.
- MIT license, README, privacy statement, and the licenses of all included software.

## Real cleaning in Windows Sandbox

The signed test build cleaned a throwaway Windows, with nothing pretended:

- A 293 MB file went to the real Recycle Bin, which was then emptied.
- The helper cleaned Windows temp and the Windows Update cache. The update service was running again afterwards, and the helper closed.
- New files and everything outside the categories stayed.
- While Windows was installing something, the app refused to clean the update cache, as it should.

Windows Sandbox has no admin prompt, so **accepting and declining the prompt is still untested** (task 2B.10).

## The build on GitHub

The workflows haven't run on GitHub yet. These parts were tested on a PC and in Windows Sandbox, with unsigned files:

- A fresh copy of the source, with Windows line endings, passed every check and built the installer.
- All Go tests pass as administrator with a short temp folder name, which is how GitHub runs them.
- The installer and uninstaller work after being built in the two steps that SignPath needs.

## Decisions made while building

- **Wails' own updater isn't used.** It replaces a single program, and this app has two. It also doesn't sign the version number, so an old version could be passed off as new.
- **The portable version only links to the download page.** It can't replace itself.

## Before you publish

1. Make the update key and create the GitHub repository (`releasing.md`).
2. Publish 0.1.0 as an unsigned pre-release, after the tests below, and then apply to SignPath. They only accept projects that already have a release.
3. Test on Windows 10 22H2 (5.7), and test the admin prompt (2B.10).
4. Finish the open gates of earlier phases: 1.19, 1.20, 2A.23, 2A.25, 2B.12, 3.11, and 4.7 to 4.9.
