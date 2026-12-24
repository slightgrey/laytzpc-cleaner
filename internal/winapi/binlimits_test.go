package winapi

import "testing"

func TestDefaultBinCapacity(t *testing.T) {
	// Real drives, with the limit that Windows itself saved for them in MB.
	for total, want := range map[int64]int64{1023019053056: 50836, 255533772800: 14232, 40 << 30: 4096} {
		if got := defaultBinCapacity(total) >> 20; got < want-10 || got > want+10 {
			t.Errorf("%d bytes: got %d MB, want about %d MB", total, got, want)
		}
	}
}
