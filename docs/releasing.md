# How to release a new version

GitHub builds the files, and SignPath signs them. Nothing is published until you do it by hand in the last step.

## Once, before the first release

1. **Turn on two-factor authentication** for your GitHub account. SignPath requires it.
2. **Make the update key.** Run this in the project folder:

   ```
   go run ./cmd/release keygen C:\Users\<you>\laytzpc-release\update.key
   ```

   It also writes the public half to `internal/update/publickey.txt`. Commit that file.

   **Back up the private key, and never commit, share or upload it, not even to GitHub.** Whoever has it can send updates to everyone who uses the app. If you lose it, the installed apps can't be updated from inside any more.
3. **Create the public GitHub repository** named in `ReleasesPage` in `internal/appinfo/appinfo.go`, and push `main`.
4. **Publish 0.1.0 as an unsigned pre-release.** SignPath only accepts projects that are "already released in the form that should be signed". This is the only release that may be unsigned. Follow the steps below, but skip the SignPath approval, expect a result called `NOT-SIGNED`, and say clearly in the release notes that this version isn't signed. Mark it as a pre-release instead of the latest release. The update check won't find anything until there is a full release.
5. **Apply** at [signpath.org/apply](https://signpath.org/apply). They decide, and there is no appeal. Their [terms](https://signpath.org/terms) also ask for a "verifiable reputation", which a brand new project may not have yet.

## Once, after SignPath accepts the project

1. In SignPath, add the trusted build system **GitHub.com** and link it to the project.
2. Give the project the slug `laytzpc-cleaner` and a signing policy with the slug `release-signing`, with you as the approver.
3. Add two artifact configurations with the slugs `programs` and `installer`. Paste the contents of the files in `.signpath`.
4. In the GitHub repository, under **Settings > Secrets and variables > Actions**, add the secret `SIGNPATH_API_TOKEN` and the variable `SIGNPATH_ORGANIZATION_ID`.
5. In `README.md`, replace the sentence that says releases aren't signed yet.

## For every version

1. Change the version in `internal/appinfo/appinfo.go` and in the four files in `build/windows`. A test fails if they differ. Merge it into `main`.
2. Push a tag with the same version, such as `v1.0.0`. This starts the **Release** workflow. It runs every test and stops at the first problem.
3. **Approve in SignPath, twice:** first the programs, then the installer. Check each time that the request comes from the tag you just pushed. The workflow waits up to two hours for each.
4. Download the result from the workflow run and unpack it into `bin/release`. If it is called `NOT-SIGNED`, SignPath isn't set up.
5. Describe the update, on your own PC, where the private key is:

   ```
   go run ./cmd/release describe C:\Users\<you>\laytzpc-release\update.key bin/release
   ```

6. Test the files on a clean PC.
7. Create a GitHub release for the tag. Attach the installer, the portable zip and `update.json`, without renaming them. Add a link to the code signing policy in the README. Mark the release as the latest one, because that is where the app looks.

To test the packaging on your own PC, use `wails3 task package`. Its files are never signed.

## How the app checks an update

- `update.json` holds the version, size and checksum of the installer, signed with the update key. The app looks at nothing in it until the signature is right.
- The update key never leaves your PC, so someone who takes over the GitHub repository still can't send out an update.
- It only offers versions that are newer than itself.
- The installer is saved only if its size and checksum match. It stays locked between the last check and its start, so nothing can swap it.
- Connections without encryption are refused.

**What this doesn't cover:** someone who controls the releases page can hide a new version, but can't offer a fake one.
