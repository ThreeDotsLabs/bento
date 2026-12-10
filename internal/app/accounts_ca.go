package app

import (
	"crypto/tls"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/httpsroute"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type agentCA struct {
	dir  string
	fsys files.FS

	once            sync.Once
	err             error
	ca              *httpsroute.CA
	certPEM, keyPEM []byte
}

const (
	caCertFile = "ca.pem"
	caKeyFile  = "ca-key.pem"
)

func (c *agentCA) CertPath() string {
	if c == nil || c.load() != nil {
		return ""
	}
	return filepath.Join(c.dir, caCertFile)
}

func (c *agentCA) load() error {
	c.once.Do(func() {
		if c.dir == "" {
			c.err = errors.New("no folder for bento's certificate authority")
			return
		}
		cert, key, err := readCA(c.fsys, c.dir)
		if err != nil {
			cert, key, err = makeCA(c.fsys, c.dir)
		}
		if err != nil {
			c.err = err
			return
		}
		c.certPEM, c.keyPEM = cert, key
		c.ca, c.err = httpsroute.ParseCA(cert, key)
	})
	return c.err
}

func readCA(fsys files.FS, dir string) (certPEM, keyPEM []byte, err error) {
	cb, err := fsys.ReadFile(filepath.Join(dir, caCertFile))
	if err != nil {
		return nil, nil, err
	}
	kb, err := fsys.ReadFile(filepath.Join(dir, caKeyFile))
	if err != nil {
		return nil, nil, err
	}
	ca, err := httpsroute.ParseCA(cb, kb)
	if err != nil {
		return nil, nil, err
	}
	if time.Now().After(ca.Cert.NotAfter.Add(-30 * 24 * time.Hour)) {
		return nil, nil, errors.New("about to expire")
	}
	return cb, kb, nil
}

func makeCA(fsys files.FS, dir string) (certPEM, keyPEM []byte, err error) {
	cert, key, err := httpsroute.MakeCA()
	if err != nil {
		return nil, nil, err
	}
	if err := fsys.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, fmt.Errorf("bento's certificate authority: %w", err)
	}
	if err := fsys.WriteFile(filepath.Join(dir, caKeyFile), key, 0o600); err != nil {
		return nil, nil, fmt.Errorf("bento's certificate authority: %w", err)
	}
	if err := fsys.WriteFile(filepath.Join(dir, caCertFile), cert, 0o644); err != nil {
		return nil, nil, fmt.Errorf("bento's certificate authority: %w", err)
	}
	return cert, key, nil
}

func (c *agentCA) PEM() ([]byte, error) {
	if c == nil {
		return nil, errors.New("no certificate authority")
	}
	if err := c.load(); err != nil {
		return nil, err
	}
	return c.certPEM, nil
}

func (c *agentCA) shared() (*httpsroute.CA, error) {
	if c == nil {
		return nil, errors.New("no certificate authority")
	}
	if err := c.load(); err != nil {
		return nil, err
	}
	return c.ca, nil
}

func (c *agentCA) leaf(host string) (*tls.Certificate, error) {
	ca, err := c.shared()
	if err != nil {
		return nil, err
	}
	return ca.Leaf(host)
}
