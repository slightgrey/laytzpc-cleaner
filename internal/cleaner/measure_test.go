package cleaner

import (
	"fmt"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/testutil"
)

// TestMeasureFreed compares the reported space with the drive's free space.
// Other programs also use the drive, so it only runs when asked.
func TestMeasureFreed(t *testing.T) {
	if os.Getenv("LAYTZPC_MEASURE") == "" {
		t.Skip("set LAYTZPC_MEASURE=1 to run this")
	}
	p := newPC(t)
	for i := range 60 {
		testutil.Age(t, testutil.File(t, 10<<20+i*1000, p.temp, fmt.Sprintf("%d.tmp", i)), 100, 100)
	}
	free := func() (n uint64) {
		time.Sleep(2 * time.Second)
		if err := windows.GetDiskFreeSpaceEx(windows.StringToUTF16Ptr(p.temp), &n, nil, nil); err != nil {
			t.Fatal(err)
		}
		return n
	}
	preview := p.scan(t, "user-temp")
	before := free()
	r := p.clean(t, preview, "user-temp")
	change := int64(free() - before)
	t.Logf("reported %.1f MB freed; free space grew by %.1f MB", float64(r.Freed())/(1<<20), float64(change)/(1<<20))
}
