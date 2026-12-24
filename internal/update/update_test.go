package update

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type server struct {
	*httptest.Server
	manifest, setup []byte
	redirect        string
	agents          []string
}

func newServer(t *testing.T) *server {
	s := &server{}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.agents = append(s.agents, r.UserAgent())
		switch {
		case s.redirect != "":
			http.Redirect(w, r, s.redirect, http.StatusFound)
		case r.URL.Path == "/latest/download/update.json" && s.manifest != nil:
			w.Write(s.manifest)
		case r.URL.Path == "/download/v1.2.0/laytzpc-cleaner-1.2.0-setup.exe":
			w.Write(s.setup)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func keys(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return public, private
}

func describe(t *testing.T, key ed25519.PrivateKey, version string, setup []byte) []byte {
	t.Helper()
	data, err := Describe(key, version, setup)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestGenuineUpdate(t *testing.T) {
	public, private := keys(t)
	s := newServer(t)
	s.setup = []byte("the new installer")
	s.manifest = describe(t, private, "1.2.0", s.setup)
	c := &Client{Key: public, Current: "1.1.9", Page: s.URL, Transport: s.Client().Transport}
	m, err := c.Check(context.Background())
	if err != nil || m == nil || m.Version != "1.2.0" {
		t.Fatalf("got %+v, %v", m, err)
	}
	data, err := c.Download(context.Background(), *m)
	if err != nil || string(data) != string(s.setup) {
		t.Fatalf("got %q, %v", data, err)
	}
	for _, agent := range s.agents {
		if agent != "laytzpc-cleaner" {
			t.Errorf("the request says %q", agent)
		}
	}
	// An older or equal version is genuine, but not an update.
	for _, current := range []string{"1.2.0", "1.2.1", "1.10.0", "2.0.0"} {
		c.Current = current
		if m, err := c.Check(context.Background()); m != nil || err != nil {
			t.Errorf("%s: got %+v, %v", current, m, err)
		}
	}
}

func TestBadUpdatesAreRefused(t *testing.T) {
	public, private := keys(t)
	_, stranger := keys(t)
	setup := []byte("the new installer")
	good := describe(t, private, "1.2.0", setup)
	change := func(fn func(*signed)) []byte {
		var s signed
		if err := json.Unmarshal(good, &s); err != nil {
			t.Fatal(err)
		}
		fn(&s)
		data, _ := json.Marshal(s)
		return data
	}
	var plain signed
	json.Unmarshal(good, &plain)
	for name, manifest := range map[string][]byte{
		"signed by someone else": describe(t, stranger, "1.2.0", setup),
		"no signature":           change(func(s *signed) { s.Signature = nil }),
		"half a signature":       change(func(s *signed) { s.Signature = s.Signature[:32] }),
		"changed signature":      change(func(s *signed) { s.Signature[0] ^= 1 }),
		"changed version":        change(func(s *signed) { s.Manifest = []byte(strings.Replace(string(s.Manifest), "1.2.0", "9.9.9", 1)) }),
		"signed for another use": change(func(s *signed) { s.Signature = ed25519.Sign(private, s.Manifest) }),
		"only the description":   plain.Manifest,
		"empty":                  {},
		"a web page":             []byte("<html>"),
	} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			s.manifest = manifest
			c := &Client{Key: public, Current: "1.0.0", Page: s.URL, Transport: s.Client().Transport}
			if m, err := c.Check(context.Background()); !errors.Is(err, ErrSignature) || m != nil {
				t.Fatalf("got %+v, %v", m, err)
			}
		})
	}
	if _, err := Verify(nil, good); !errors.Is(err, ErrSignature) {
		t.Errorf("without a key nothing is genuine: %v", err)
	}
	for _, other := range []Manifest{{App: "other-app", Version: "1.2.0"}, {App: "laytzpc-cleaner", Version: "1.2"}, {App: "laytzpc-cleaner", Version: "1.2.0", Size: 1 << 40}} {
		data, _ := json.Marshal(other)
		data, _ = json.Marshal(signed{data, ed25519.Sign(private, append([]byte(purpose), data...))})
		if _, err := Verify(public, data); err == nil {
			t.Errorf("%+v should be refused", other)
		}
	}
}

func TestBadDownloadsAreRefused(t *testing.T) {
	public, private := keys(t)
	s := newServer(t)
	c := &Client{Key: public, Current: "1.0.0", Page: s.URL, Transport: s.Client().Transport}
	s.manifest = describe(t, private, "1.2.0", []byte("the new installer"))
	m, err := c.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "the new", "the bad installer", "the new installer and more"} {
		s.setup = []byte(bad)
		if data, err := c.Download(context.Background(), *m); err == nil || data != nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	s.redirect = "http://127.0.0.1:1/setup.exe"
	if _, err := c.Download(context.Background(), *m); !errors.Is(err, errNotSecure) {
		t.Errorf("a redirect without encryption should be refused: %v", err)
	}
	c.Page = "http://127.0.0.1:1"
	if _, err := c.Check(context.Background()); !errors.Is(err, errNotSecure) {
		t.Errorf("an address without encryption should be refused: %v", err)
	}
}
