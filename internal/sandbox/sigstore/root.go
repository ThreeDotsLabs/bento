package sigstore

import (
	"crypto"
	"crypto/x509"
	_ "embed"
	"encoding/json"
	"fmt"
	"time"
)

//go:embed trusted_root.json
var publicGoodRoot []byte

type TrustedRoot struct {
	CAs    []CA
	TLogs  []Log
	CTLogs []Log
}

type CA struct {
	URI   string
	Chain []*x509.Certificate
	Valid Window
}

type Log struct {
	URL   string
	ID    []byte
	Key   crypto.PublicKey
	Valid Window
}

type Window struct {
	Start, End time.Time
}

func (w Window) Holds(t time.Time) bool {
	return !t.Before(w.Start) && (w.End.IsZero() || !t.After(w.End))
}

func PublicGoodRoot() (*TrustedRoot, error) {
	return ParseTrustedRoot(publicGoodRoot)
}

func ParseTrustedRoot(b []byte) (*TrustedRoot, error) {
	type window struct {
		Start time.Time `json:"start"`
		End   time.Time `json:"end"`
	}
	type log struct {
		BaseURL   string `json:"baseUrl"`
		PublicKey struct {
			RawBytes []byte `json:"rawBytes"`
			ValidFor window `json:"validFor"`
		} `json:"publicKey"`
		LogID struct {
			KeyID []byte `json:"keyId"`
		} `json:"logId"`
	}
	var r struct {
		MediaType string `json:"mediaType"`
		TLogs     []log  `json:"tlogs"`
		CTLogs    []log  `json:"ctlogs"`
		CAs       []struct {
			URI       string `json:"uri"`
			CertChain struct {
				Certificates []struct {
					RawBytes []byte `json:"rawBytes"`
				} `json:"certificates"`
			} `json:"certChain"`
			ValidFor window `json:"validFor"`
		} `json:"certificateAuthorities"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("the trusted root isn't JSON: %w", err)
	}
	if r.MediaType != "application/vnd.dev.sigstore.trustedroot+json;version=0.1" {
		return nil, fmt.Errorf("the trusted root is %q, not a version 0.1 trusted root", r.MediaType)
	}
	logs := func(in []log, what string) ([]Log, error) {
		var out []Log
		for _, l := range in {
			key, err := x509.ParsePKIXPublicKey(l.PublicKey.RawBytes)
			if err != nil {
				return nil, fmt.Errorf("the trusted root's %s %s has a key that doesn't read: %w", what, l.BaseURL, err)
			}
			out = append(out, Log{URL: l.BaseURL, ID: l.LogID.KeyID, Key: key,
				Valid: Window{Start: l.PublicKey.ValidFor.Start, End: l.PublicKey.ValidFor.End}})
		}
		return out, nil
	}
	var root TrustedRoot
	var err error
	if root.TLogs, err = logs(r.TLogs, "log"); err != nil {
		return nil, err
	}
	if root.CTLogs, err = logs(r.CTLogs, "CT log"); err != nil {
		return nil, err
	}
	for _, ca := range r.CAs {
		c := CA{URI: ca.URI, Valid: Window{Start: ca.ValidFor.Start, End: ca.ValidFor.End}}
		for _, raw := range ca.CertChain.Certificates {
			cert, err := x509.ParseCertificate(raw.RawBytes)
			if err != nil {
				return nil, fmt.Errorf("the trusted root's CA %s has a certificate that doesn't read: %w", ca.URI, err)
			}
			c.Chain = append(c.Chain, cert)
		}
		if len(c.Chain) == 0 {
			return nil, fmt.Errorf("the trusted root's CA %s has no certificate", ca.URI)
		}
		root.CAs = append(root.CAs, c)
	}
	return &root, nil
}
