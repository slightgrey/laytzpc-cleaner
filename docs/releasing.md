# How to release a new version

Nothing here uploads anything. You publish by hand in the last step.

## Once, before the first release

1. **Get a code signing certificate.** Until then, only `wails3 task package` works, and its unsigned files are for testing only.

   | Option | Cost | Shown as publisher | Needs |
   |---|---|---|---|
   | [SignPath Foundation](https://signpath.org/terms) | Free | SignPath Foundation | An accepted open source project, a public repository and automated builds. `sign.ps1` must be changed, because they sign on their own servers |
   | [Certum Open Source](https://shop.certum.eu/code-signing.html) | From about 69 euros | Your real name | Proof of who you are |
   | A standard certificate | Roughly 219 US dollars a year | Your name or company | Proof of who you are |

   Prices are from December 2026. Check them before you buy.
2. **Make the update key.** Run this in the project folder:

   ```
   go run ./cmd/release keygen C:\Users\<you>\laytzpc-release\update.key
   ```

   It also writes the public half to `internal/update/publickey.txt`. Commit that file.

   **Back up the private key, and never commit or share it.** Whoever has it can send updates to everyone who uses the app. If you lose it, the installed apps can't be updated from inside any more.
3. **Create the GitHub repository** named in `ReleasesPage` in `internal/appinfo/appinfo.go`.

## For every version

1. Change the version in `internal/appinfo/appinfo.go` and in the four files in `build/windows`. A test fails if they differ.
2. Set the certificate and the key, then build:

   ```
   $env:LAYTZPC_SIGN_THUMBPRINT = '<thumbprint of your certificate>'
   $env:LAYTZPC_UPDATE_KEY = 'C:\Users\<you>\laytzpc-release\update.key'
   wails3 task release
   ```

   This runs every test, signs the app, the helper, the uninstaller and the installer, and checks each signature. It stops at the first problem.
3. Test the files in `bin/release` on a clean PC.
4. Create a GitHub release with the tag `v<version>`, such as `v1.0.0`. Attach these three files without renaming them:
   - `laytzpc-cleaner-<version>-setup.exe`
   - `laytzpc-cleaner-<version>-portable.zip`
   - `update.json`

Mark it as the latest release. The app reads `update.json` from the latest one.

## How the app checks an update

- `update.json` holds the version, size and checksum of the installer, signed with the update key. The app looks at nothing in it until the signature is right.
- It only offers versions that are newer than itself.
- The installer is saved only if its size and checksum match. It stays locked between the last check and its start, so nothing can swap it.
- Connections without encryption are refused.

**What this doesn't cover:** someone who controls the releases page can hide a new version, but can't offer a fake one.
