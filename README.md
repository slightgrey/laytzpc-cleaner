# LaytzPC Cleaner

A free Windows app that shows what uses your disk space and safely removes what you don't need. You see what will go before anything is deleted, and nothing happens until you confirm.

![The list of big files on drive C, with two files selected to move to the Recycle Bin](docs/screenshots/big-files.png)

## What it does

- **Finds big files and folders** on each drive. Big files you pick go to the Recycle Bin, so you can restore them.
- **Cleans up** temporary files, browser caches, thumbnails, crash reports, the Recycle Bin and downloaded Windows updates.
- **Helps developers:** removes `node_modules` folders of old projects, clears npm and Composer caches, removes Docker build leftovers, and finds old backups.
- **Keeps a history** of every cleanup for 30 days, including what was skipped and why.

It never touches your browser passwords, cookies or history, installed programs, or anything on your exclude list. It has no ads, account or paid version, and it never runs in the background.

## Screenshots

| Clean up | Developer |
|---|---|
| ![Clean up: temporary files, caches and crash reports with their sizes](docs/screenshots/clean-up.png) | ![Developer: node_modules folders of old projects with their sizes](docs/screenshots/developer.png) |

It follows the light or dark setting of Windows:

![The home screen in dark mode](docs/screenshots/home-dark.png)

The files in these pictures are made up.

## Install

You need Windows 11, or Windows 10 version 22H2, on a 64-bit Intel or AMD processor.

Download it from the [releases page](https://github.com/slightgrey/laytzpc-cleaner/releases):

| Version | Best for |
|---|---|
| **Installer** (`…-setup.exe`) | Most people. It goes into Program Files, and needs admin permission once. |
| **Portable** (`…-portable.zip`) | Trying it out. Unzip it and open `laytzpc-cleaner.exe`. |

**Use the installer if you want to clean files that belong to Windows.** That part runs as admin. In Program Files, other programs can't replace it. In a normal folder they can.

Windows may show a "Windows protected your PC" message for a new app that few people have downloaded yet. Only go on if you got the file from the releases page above. For signed releases, the publisher must be **SignPath Foundation**. See the [code signing policy](#code-signing-policy).

The app needs Microsoft Edge WebView2, which almost every PC already has. If yours doesn't, the app tells you and offers to open Microsoft's download page.

## Uninstall

Open **Settings > Apps > Installed apps** and uninstall LaytzPC Cleaner. It asks whether to remove your settings and history too. If someone else's admin account approves the uninstall, your own settings stay. You can then delete `%LOCALAPPDATA%\LaytzPC Cleaner` yourself.

For the portable version, delete its folder and `%LOCALAPPDATA%\LaytzPC Cleaner`.

## Privacy

The app collects nothing and sends nothing, unless you turn on the update check. Its logs stay on your PC, and **they contain file names and paths**. Look through them before you share them. See the [privacy statement](PRIVACY.md).

This program will not transfer any information to other networked systems unless specifically requested by the user or the person installing or operating it.

## Code signing policy

**Releases aren't signed yet.** The project plans to apply for this:

> Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org)

- **Committers, reviewers and approvers:** [slightgrey](https://github.com/slightgrey). Changes from anyone else are reviewed before they are merged, and every release is approved by hand.
- **Builds:** signed files are built by GitHub from the source code in this repository, never on someone's PC.
- **Privacy:** see the [privacy statement](PRIVACY.md).

## Good to know

- Cleaned files are deleted permanently. Only big files and backups that you pick go to the Recycle Bin.
- If you move a file that is synced with OneDrive to the Recycle Bin, it also disappears from your other devices. The app warns you first.
- Files that are in use, read-only or changed since the preview are skipped. That's normal.

## Build it yourself

You need Go 1.26 or newer, Node.js 22, and the Wails command line tool:

```
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
wails3 task check      # all automated tests
wails3 task build      # the app and its admin helper, in bin
wails3 task package    # unsigned installer and portable zip, in bin/unsigned (needs NSIS)
```

The [safety rules](docs/safety-rules.md) come before every feature. All code that deletes files is in `internal/safety`, and a test fails if it appears anywhere else. To make a release, see [docs/releasing.md](docs/releasing.md).

## License

[MIT](LICENSE). The licenses of the software it includes are in `THIRD-PARTY-NOTICES.txt`, next to the app.
