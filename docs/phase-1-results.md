# Phase 1 results: Scan only

Tested on 24 December 2026. AMD Ryzen 5 7600X, 31 GB memory, Windows 11 Pro (build 26300), antivirus on.

## "Done when" list

| Item | Result |
|---|---|
| Totals match a fixture, including hard links | Pass |
| Junctions and symlinks not followed, no loops | Pass for real junctions. Symlink detection is unit tested; the test with real symlinks was skipped because Windows doesn't allow creating them on this PC |
| OneDrive listed, nothing downloaded | Pass with a simulated online-only file. **Not confirmed on real cloud files:** OneDrive on this PC holds one local file |
| Access-denied folders reported | Pass |
| Long paths and Unicode names | Pass |
| Cancel within 1 second | Pass: 76 ms while scanning C: |
| UI responsive with 500,000+ files | Pass with 905,421 files: slowest frame while scanning 16 ms, slowest jump in the list 38 ms |
| No deletion code, enforced by a check | Pass. The check was seen to fail on a planted `os.Remove` |

## Speed and memory

| Scan | Files | Time | Memory |
|---|---|---|---|
| D: (SATA SSD), first scan of the session | 905,373 | 42 s | not measured in the app |
| D:, repeat scan in the app | 905,421 | about 1 s | app 251 MB peak, WebView2 343 MB |
| C: (NVMe SSD), first scan of the session, engine only | 2,517,075 | 27 s | 680 MB reserved by Go |

The targets (500,000 files in under 60 seconds and under 500 MB) are met. A scan of 2.5 million files goes over 500 MB, but that is five times the target size.

**Still to do:** the first scan after a restart (task 1.19). To measure it, restart, then run this in the project folder:

```
$env:LAYTZPC_MEASURE = 'D:\'; go test ./internal/scanner -run TestMeasure -v
```
