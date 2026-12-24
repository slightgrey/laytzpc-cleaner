// Release prepares the files for a new version. It never runs on users' PCs and
// uploads nothing. See docs/releasing.md.
package main

import (
	"archive/zip"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"laytzpc-cleaner/internal/appinfo"
	"laytzpc-cleaner/internal/update"
)

const publicKeyFile = "internal/update/publickey.txt"

func main() {
	args := os.Args[1:]
	commands := map[string]struct {
		count int
		run   func([]string) error
	}{
		"version":  {0, func([]string) error { fmt.Print(appinfo.Version); return nil }},
		"keygen":   {1, func(a []string) error { return keygen(a[0], publicKeyFile) }},
		"describe": {2, func(a []string) error { return describe(a[0], a[1]) }},
		"portable": {2, func(a []string) error { return portable(a[0], a[1]) }},
		"notices":  {2, func(a []string) error { return notices(a[0], a[1]) }},
	}
	if len(args) > 0 {
		if c, ok := commands[args[0]]; ok && len(args)-1 == c.count {
			if err := c.run(args[1:]); err != nil {
				fmt.Fprintln(os.Stderr, "Error:", err)
				os.Exit(1)
			}
			return
		}
	}
	fmt.Fprintln(os.Stderr, `Use one of these from the project folder:
  release version
  release keygen <new private key file>
  release describe <private key file> <release folder>
  release portable <folder with the programs> <release folder>
  release notices <app.exe> <output file>`)
	os.Exit(2)
}

// keygen makes the key pair that updates are signed with. It never replaces a
// key, because people who have the app could then never update again.
func keygen(private, public string) error {
	path, err := filepath.Abs(private)
	if err != nil {
		return err
	}
	here, err := os.Getwd()
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(here, path); err == nil && !strings.HasPrefix(rel, "..") {
		return errors.New("keep the private key outside the project folder, so that it can't be published by mistake")
	}
	if old, err := os.ReadFile(public); err != nil || len(strings.TrimSpace(string(old))) > 0 {
		return fmt.Errorf("%s already holds a key, or can't be read", public)
	}
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(base64.StdEncoding.EncodeToString(key.Seed()) + "\n")
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := os.WriteFile(public, []byte(base64.StdEncoding.EncodeToString(pub)+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Printf("The private key is in %s\nMake a backup of it and never share it. Without it, you can't release updates.\n", path)
	return nil
}

func readKey(path string) (ed25519.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("that isn't a private key made by this program")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// describe writes the signed file that the update check reads.
func describe(keyFile, folder string) error {
	key, err := readKey(keyFile)
	if err != nil {
		return err
	}
	if !update.PublicKey().Equal(key.Public()) {
		return errors.New("this private key doesn't belong to the public key in the app, so the app would refuse the update")
	}
	setup, err := os.ReadFile(filepath.Join(folder, update.SetupName(appinfo.Version)))
	if err != nil {
		return err
	}
	data, err := update.Describe(key, appinfo.Version, setup)
	if err != nil {
		return err
	}
	if _, err := update.Verify(update.PublicKey(), data); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folder, update.ManifestName), data, 0o644)
}

// portable puts the files that the installer installs into a zip file.
func portable(from, folder string) error {
	name := appinfo.ID + "-" + appinfo.Version + "-portable.zip"
	out, err := os.Create(filepath.Join(folder, name))
	if err != nil {
		return err
	}
	z := zip.NewWriter(out)
	for _, file := range []string{appinfo.ID + ".exe", appinfo.ID + "-helper.exe", "LICENSE.txt", "THIRD-PARTY-NOTICES.txt"} {
		err = errors.Join(err, add(z, filepath.Join(from, file), appinfo.Name+"/"+file))
	}
	return errors.Join(err, z.Close(), out.Close())
}

func add(z *zip.Writer, path, name string) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()})
	if err != nil {
		return err
	}
	_, err = io.Copy(w, in)
	return err
}
