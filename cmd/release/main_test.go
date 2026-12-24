package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKeygenNeverReplacesAKey(t *testing.T) {
	folder := t.TempDir()
	private, public := filepath.Join(folder, "secret", "update.key"), filepath.Join(folder, "publickey.txt")
	if err := keygen(private, public); err == nil {
		t.Fatal("it should stop if the public key file is missing")
	}
	if err := os.WriteFile(public, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := keygen(private, public); err != nil {
		t.Fatal(err)
	}
	key, err := readKey(private)
	if err != nil || len(key) == 0 {
		t.Fatal(err)
	}
	if err := keygen(private+"2", public); err == nil {
		t.Error("it replaced the public key")
	}
	os.WriteFile(public, nil, 0o644)
	if err := keygen(private, public); err == nil {
		t.Error("it replaced the private key")
	}
	if err := keygen("update.key", public); err == nil {
		t.Error("it put the private key in the project folder")
	}
}
