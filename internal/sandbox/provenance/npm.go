package provenance

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

const (
	npmRegistry = "https://registry.npmjs.org"
	unpkg       = "https://unpkg.com"
)

func npmIntegrity(ctx context.Context, g Getter, pkg, version string) (string, error) {
	var v struct {
		Dist struct {
			Integrity string `json:"integrity"`
		} `json:"dist"`
	}
	if err := getJSON(ctx, g, npmRegistry+"/"+pkgPath(pkg)+"/"+url.PathEscape(version), &v); err != nil {
		return "", fmt.Errorf("reading npm's %s@%s: %w", pkg, version, err)
	}
	if !strings.HasPrefix(v.Dist.Integrity, "sha512-") {
		return "", fmt.Errorf("npm's %s@%s has no sha512 integrity (%q)", pkg, version, v.Dist.Integrity)
	}
	return v.Dist.Integrity, nil
}

func npmSLSABundle(ctx context.Context, g Getter, pkg, version string) ([]byte, error) {
	var a struct {
		Attestations []struct {
			PredicateType string          `json:"predicateType"`
			Bundle        json.RawMessage `json:"bundle"`
		} `json:"attestations"`
	}
	err := getJSON(ctx, g, npmRegistry+"/-/npm/v1/attestations/"+pkgPath(pkg)+"@"+url.PathEscape(version), &a)
	if notFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading npm's attestations of %s@%s: %w", pkg, version, err)
	}
	for _, at := range a.Attestations {
		if at.PredicateType == predicateSLSA {
			return at.Bundle, nil
		}
	}
	return nil, nil
}

func npmFileIntegrity(ctx context.Context, g Getter, pkg, version string) (map[string]string, error) {
	var m struct {
		Files []struct {
			Path      string `json:"path"`
			Integrity string `json:"integrity"`
		} `json:"files"`
	}
	if err := getJSON(ctx, g, unpkg+"/"+pkg+"@"+url.PathEscape(version)+"/?meta", &m); err != nil {
		return nil, fmt.Errorf("listing the files of %s@%s: %w", pkg, version, err)
	}
	out := make(map[string]string, len(m.Files))
	for _, f := range m.Files {
		out[strings.TrimPrefix(f.Path, "/")] = f.Integrity
	}
	return out, nil
}

func pkgPath(pkg string) string {
	scope, name, ok := strings.Cut(pkg, "/")
	if !ok {
		return url.PathEscape(pkg)
	}
	return url.PathEscape(scope) + "/" + url.PathEscape(name)
}

func sriHex(sri string) (alg, hexDigest string, err error) {
	alg, b64, ok := strings.Cut(sri, "-")
	if !ok {
		return "", "", fmt.Errorf("integrity %q has no algorithm", sri)
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", "", fmt.Errorf("integrity %q isn't base64: %w", sri, err)
	}
	return alg, hex.EncodeToString(raw), nil
}
