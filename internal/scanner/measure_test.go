package scanner

import (
	"os"
	"runtime"
	"testing"
)

// TestMeasure scans a real folder without changing it, to measure speed and
// memory. It only runs when asked:
//
//	$env:LAYTZPC_MEASURE = 'C:\'; go test ./internal/scanner -run TestMeasure -v
func TestMeasure(t *testing.T) {
	root := os.Getenv("LAYTZPC_MEASURE")
	if root == "" {
		t.Skip("set LAYTZPC_MEASURE to a folder to run this")
	}
	r := scan(t, root)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	runtime.GC()
	runtime.ReadMemStats(&after)
	t.Logf("%s: %d files, %d folders, %.1f GB on disk, %d folders skipped", r.Root,
		r.TotalFiles(), r.TotalFolders(), float64(r.TotalOnDisk())/(1<<30), len(r.Skipped))
	t.Logf("took %v; Go memory from Windows %d MB, still used %d MB",
		r.Took.Round(1e6), before.Sys>>20, after.HeapAlloc>>20)
}
