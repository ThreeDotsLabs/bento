package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/serverbin"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "serversign:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 2 && args[0] == "manifest":
		return manifest(args[1], "")
	case len(args) == 3 && args[0] == "manifest":
		return manifest(args[1], args[2])
	case len(args) == 3 && args[0] == "sign":
		return sign(args[1], args[2])
	case len(args) == 2 && args[0] == "keygen":
		return keygen(args[1])
	case len(args) == 2 && args[0] == "public":
		k, err := readKey(args[1])
		if err != nil {
			return err
		}
		fmt.Println(base64.StdEncoding.EncodeToString(k.Public().(ed25519.PublicKey)))
		return nil
	}
	return errors.New("usage: serversign manifest DIR [VERSION] | sign DIR KEYFILE | public KEYFILE | keygen KEYFILE")
}

func manifest(dir, version string) error {
	m := serverbin.Manifest{Revision: remenvapi.Revision, Version: version, ServerVersion: remenvapi.Version.String(), Files: map[string]serverbin.Entry{}}
	files, err := filepath.Glob(filepath.Join(dir, "bento-server-linux-*"))
	if err != nil {
		return err
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		h := sha256.Sum256(b)
		name := filepath.Base(f)
		m.Files["linux/"+strings.TrimPrefix(name, "bento-server-linux-")] = serverbin.Entry{Name: name, SHA256: hex.EncodeToString(h[:]), Size: int64(len(b))}
	}
	if len(m.Files) == 0 {
		return fmt.Errorf("no bento-server-linux-* in %s: run make server", dir)
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(dir, "manifest.sig"))
	return os.WriteFile(filepath.Join(dir, "manifest.json"), append(b, '\n'), 0o644)
}

func sign(dir, keyFile string) error {
	k, err := readKey(keyFile)
	if err != nil {
		return err
	}
	man, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "manifest.sig"), ed25519.Sign(k, man), 0o644)
}

func keygen(p string) error {
	_, k, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("a key not written: %w", err)
	}
	if err := pem.Encode(f, &pem.Block{Type: "PRIVATE KEY", Bytes: der}); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func readKey(p string) (ed25519.PrivateKey, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	blk, _ := pem.Decode(b)
	if blk == nil {
		return nil, fmt.Errorf("%s holds no PEM key", p)
	}
	k, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	if err != nil {
		return nil, err
	}
	ek, ok := k.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%s is not an ed25519 key", p)
	}
	return ek, nil
}
