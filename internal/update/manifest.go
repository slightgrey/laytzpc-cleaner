// Package update looks for new versions of this app and checks that they are
// genuine. It is the only package that uses the network, and does so only when
// it is called. See docs/releasing.md for the other side.
package update

import (
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"laytzpc-cleaner/internal/appinfo"
)

// ErrSignature means that an update isn't signed with the app's own key.
var ErrSignature = errors.New("the update isn't signed by the makers of this app")

// ManifestName is the file that describes the newest version.
const ManifestName = "update.json"

const maxSetup = 200 << 20

// The part of the key that everyone may know. It is written by "release keygen"
// and is empty until then, which turns updates off.
//
//go:embed publickey.txt
var publicKey string

// PublicKey returns the key that updates must be signed with, or nil.
func PublicKey() ed25519.PublicKey {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(publicKey))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil
	}
	return key
}

// Manifest describes one version of the app.
type Manifest struct {
	App     string `json:"app"`
	Version string `json:"version"`
	Size    int64  `json:"size"`
	SHA256  []byte `json:"sha256"`
}

// Sum returns the checksum of the installer.
func (m Manifest) Sum() [sha256.Size]byte { return [sha256.Size]byte(m.SHA256) }

func (m Manifest) valid() bool {
	return m.App == appinfo.ID && parse(m.Version) != nil && m.Size > 0 && m.Size <= maxSetup && len(m.SHA256) == sha256.Size
}

type signed struct {
	Manifest  []byte `json:"manifest"` // the exact bytes that were signed
	Signature []byte `json:"signature"`
}

// The signature covers this too, so a signature made for something else with
// the same key is worthless here.
const purpose = appinfo.ID + " update 1\n"

// Describe makes the signed description of an installer.
func Describe(key ed25519.PrivateKey, version string, setup []byte) ([]byte, error) {
	sum := sha256.Sum256(setup)
	m := Manifest{App: appinfo.ID, Version: version, Size: int64(len(setup)), SHA256: sum[:]}
	if !m.valid() || len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("the version, the installer or the key isn't valid")
	}
	data, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(signed{data, ed25519.Sign(key, append([]byte(purpose), data...))}, "", "  ")
}

// Verify returns the description if it is signed with the key. Nothing in it is
// looked at before that.
func Verify(key ed25519.PublicKey, data []byte) (Manifest, error) {
	var s signed
	var m Manifest
	if len(key) != ed25519.PublicKeySize || json.Unmarshal(data, &s) != nil || !ed25519.Verify(key, append([]byte(purpose), s.Manifest...), s.Signature) {
		return m, ErrSignature
	}
	if err := json.Unmarshal(s.Manifest, &m); err != nil {
		return m, err
	}
	if !m.valid() {
		return m, errors.New("the description of the update isn't valid")
	}
	return m, nil
}

// SetupName is the file name of the installer of a version.
func SetupName(version string) string { return appinfo.ID + "-" + version + "-setup.exe" }

var versionForm = regexp.MustCompile(`^(0|[1-9]\d{0,4})\.(0|[1-9]\d{0,4})\.(0|[1-9]\d{0,4})$`)

func parse(version string) []int {
	parts := versionForm.FindStringSubmatch(version)
	if parts == nil {
		return nil
	}
	numbers := make([]int, 3)
	for i := range numbers {
		numbers[i], _ = strconv.Atoi(parts[i+1])
	}
	return numbers
}

// newer reports whether version a comes after b.
func newer(a, b string) bool {
	x, y := parse(a), parse(b)
	if x == nil || y == nil {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}
