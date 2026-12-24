# Safety rules

The app follows these rules every time it deletes something. They come before every feature.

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
   - Browser profiles, except the cache folders named in `rules`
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

## Admin rights
- The app runs as a standard user.
- Ask for elevation only when the user starts an admin category.
- Use a short-lived elevated helper. It accepts only **built-in category IDs**, **snapshot IDs** and the exclude list (which can only reduce what is deleted). It never accepts paths to delete.
- The helper scans the category itself, keeps its own file list, and returns that list with a snapshot ID for the preview. Cleaning accepts only that ID, once.
- The helper repeats all safety checks itself.
- The helper finds system folders by asking Windows, never from environment variables, which a standard user can change.
- Only the app instance that started the helper can talk to it.

## Rule format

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
- `risk` is `safe` or `review`, shown as the labels **Safe** and **Review first**.
