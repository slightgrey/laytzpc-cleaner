package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"laytzpc-cleaner/internal/appinfo"
)

const maxManifest = 64 << 10

// Client gets updates from the releases page.
type Client struct {
	Key       ed25519.PublicKey // no key means no updates
	Current   string            // the version that is running
	Page      string            // the address of the releases
	Transport http.RoundTripper // nil means the real network
}

// NewClient returns the client for this version of the app.
func NewClient() *Client {
	return &Client{Key: PublicKey(), Current: appinfo.Version, Page: appinfo.ReleasesPage}
}

// Check asks for the newest version. It returns nil if this one is up to date.
func (c *Client) Check(ctx context.Context) (*Manifest, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	data, err := c.get(ctx, "/latest/download/"+ManifestName, maxManifest)
	if err != nil {
		return nil, err
	}
	m, err := Verify(c.Key, data)
	if err != nil {
		return nil, err
	}
	// Older versions are never offered, even though their signature is right.
	if !newer(m.Version, c.Current) {
		return nil, nil
	}
	return &m, nil
}

// Download gets the installer that a checked manifest describes. It returns
// nothing unless the contents match.
func (c *Client) Download(ctx context.Context, m Manifest) ([]byte, error) {
	if len(c.Key) != ed25519.PublicKeySize || !m.valid() {
		return nil, ErrSignature
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	data, err := c.get(ctx, "/download/v"+m.Version+"/"+SetupName(m.Version), m.Size)
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(data); int64(len(data)) != m.Size || !bytes.Equal(sum[:], m.SHA256) {
		return nil, ErrSignature
	}
	return data, nil
}

// get sends nothing about the user or the PC.
func (c *Client) get(ctx context.Context, path string, limit int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Page+path, nil)
	if err != nil {
		return nil, err
	}
	if request.URL.Scheme != "https" {
		return nil, errNotSecure
	}
	request.Header.Set("User-Agent", appinfo.ID)
	client := http.Client{Transport: c.Transport, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		if next.URL.Scheme != "https" {
			return errNotSecure
		}
		if len(via) > 5 {
			return errors.New("too many redirects")
		}
		next.Header.Del("Referer")
		return nil
	}}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the server answered %s", response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("the server sent more than expected")
	}
	return data, nil
}

var errNotSecure = errors.New("the connection isn't secure")
