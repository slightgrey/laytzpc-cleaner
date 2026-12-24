package app

import (
	"bytes"
	"crypto/ed25519"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"laytzpc-cleaner/internal/launch"
	"laytzpc-cleaner/internal/testutil"
	"laytzpc-cleaner/internal/update"
)

// web pretends to be the releases page and counts the requests.
type web struct {
	files    map[string][]byte
	requests int
}

func (w *web) RoundTrip(r *http.Request) (*http.Response, error) {
	w.requests++
	data, ok := w.files[r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:]]
	status := http.StatusOK
	if !ok {
		status = http.StatusNotFound
	}
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(data)), Request: r}, nil
}

func TestUpdates(t *testing.T) {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	setup := []byte("the new installer")
	manifest, err := update.Describe(private, "9.0.0", setup)
	if err != nil {
		t.Fatal(err)
	}
	w := &web{files: map[string][]byte{update.ManifestName: manifest, update.SetupName("9.0.0"): setup}}
	h := &fakeHost{}
	c := testCore(t, h)
	var started string
	var answer error
	s := NewUpdateService(c.Core, &update.Client{Key: public, Current: "1.0.0", Page: "https://example.invalid", Transport: w}, func(path string, _ [32]byte) error {
		data, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(data, setup) {
			t.Errorf("the installer is %q, %v", data, err)
		}
		started = path
		return answer
	}, true)

	// Off is the default, and nothing uses the network then.
	if got := s.State(); got.On || !got.Possible || got.Found != "" {
		t.Fatalf("got %+v", got)
	}
	if _, err := s.Check(); err != errUpdatesOff {
		t.Errorf("got %v", err)
	}
	if err := s.Install(); err != errUpdatesOff {
		t.Errorf("got %v", err)
	}
	if got, err := s.Turn(true); err != nil || !got.On {
		t.Fatalf("got %+v, %v", got, err)
	}
	if err := s.Install(); err != errNoUpdate {
		t.Errorf("got %v", err)
	}
	if w.requests != 0 {
		t.Fatalf("%d requests before the user asked", w.requests)
	}

	if got, err := s.Check(); err != nil || got.Found != "9.0.0" {
		t.Fatalf("got %+v, %v", got, err)
	}
	c.busy.Lock()
	if err := s.Install(); err != errStillBusy || started != "" {
		t.Errorf("it must wait for a cleanup: %v", err)
	}
	c.busy.Unlock()
	answer = launch.ErrDeclined
	if err := s.Install(); err == nil || h.quit {
		t.Errorf("the app should stay open: %v", err)
	}
	answer = nil
	if err := s.Install(); err != nil || !h.quit || filepath.Dir(started) != filepath.Join(c.data, "Update") {
		t.Errorf("got %v, quit %v, %s", err, h.quit, started)
	}
	c.Tidy()
	if testutil.Exists(started) {
		t.Error("the downloaded installer should be gone at the next start")
	}

	// Turning it off stops everything again, even with an update known.
	before := w.requests
	if got, err := s.Turn(false); err != nil || got.On || got.Found != "" {
		t.Errorf("got %+v, %v", got, err)
	}
	if err := s.Install(); err != errUpdatesOff || w.requests != before {
		t.Errorf("got %v, %d requests", err, w.requests-before)
	}
}

func TestUnsignedUpdateIsRefused(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	setup := []byte("the new installer")
	good, _ := update.Describe(private, "9.0.0", setup)
	w := &web{files: map[string][]byte{update.ManifestName: []byte(`{"manifest":"e30="}`), update.SetupName("9.0.0"): []byte("something else!!!")}}
	h := &fakeHost{}
	s := NewUpdateService(testCore(t, h).Core, &update.Client{Key: public, Current: "1.0.0", Page: "https://example.invalid", Transport: w}, func(string, [32]byte) error {
		t.Error("the installer must not start")
		return nil
	}, true)
	if _, err := s.Turn(true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Check(); err != errNotGenuine {
		t.Errorf("got %v", err)
	}
	w.files[update.ManifestName] = good
	if _, err := s.Check(); err != nil {
		t.Fatal(err)
	}
	if err := s.Install(); err != errNotGenuine || h.quit {
		t.Errorf("got %v", err)
	}
	if testutil.Exists(filepath.Join(s.core.data, "Update")) {
		t.Error("a refused installer must not be saved")
	}
}
