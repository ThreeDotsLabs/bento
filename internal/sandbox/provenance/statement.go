package provenance

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

const (
	predicateSLSA    = "https://slsa.dev/provenance/v1"
	predicateRelease = "https://in-toto.io/attestation/release/v0.2"
)

type statement struct {
	PredicateType string `json:"predicateType"`
	Subject       []struct {
		Name   string            `json:"name"`
		Digest map[string]string `json:"digest"`
	} `json:"subject"`
	Predicate json.RawMessage `json:"predicate"`
}

func readStatement(bundle []byte) (statement, error) {
	var b struct {
		DSSE struct {
			Payload     string `json:"payload"`
			PayloadType string `json:"payloadType"`
		} `json:"dsseEnvelope"`
	}
	if err := json.Unmarshal(bundle, &b); err != nil {
		return statement{}, fmt.Errorf("the bundle isn't JSON: %w", err)
	}
	if b.DSSE.PayloadType != "application/vnd.in-toto+json" {
		return statement{}, fmt.Errorf("the bundle holds %q, not an in-toto statement", b.DSSE.PayloadType)
	}
	payload, err := base64.StdEncoding.DecodeString(b.DSSE.Payload)
	if err != nil {
		return statement{}, fmt.Errorf("the bundle's payload isn't base64: %w", err)
	}
	var st statement
	if err := json.Unmarshal(payload, &st); err != nil {
		return statement{}, fmt.Errorf("the bundle's statement isn't JSON: %w", err)
	}
	return st, nil
}

func (st statement) names(alg, hexDigest string) bool {
	for _, s := range st.Subject {
		if strings.EqualFold(s.Digest[alg], hexDigest) {
			return true
		}
	}
	return false
}

func (st statement) slsaBuild(from ProofKind) (Build, error) {
	var p struct {
		BuildDefinition struct {
			ExternalParameters struct {
				Workflow struct {
					Ref        string `json:"ref"`
					Repository string `json:"repository"`
					Path       string `json:"path"`
				} `json:"workflow"`
			} `json:"externalParameters"`
			ResolvedDependencies []struct {
				URI    string            `json:"uri"`
				Digest map[string]string `json:"digest"`
			} `json:"resolvedDependencies"`
		} `json:"buildDefinition"`
		RunDetails struct {
			Builder struct {
				ID string `json:"id"`
			} `json:"builder"`
			Metadata struct {
				InvocationID string `json:"invocationId"`
			} `json:"metadata"`
		} `json:"runDetails"`
	}
	if err := json.Unmarshal(st.Predicate, &p); err != nil {
		return Build{}, fmt.Errorf("the SLSA predicate doesn't read: %w", err)
	}
	w := p.BuildDefinition.ExternalParameters.Workflow
	b := Build{
		From:       from,
		Repository: w.Repository,
		Workflow:   w.Path,
		Ref:        w.Ref,
		RunURL:     p.RunDetails.Metadata.InvocationID,
		Builder:    p.RunDetails.Builder.ID,
	}
	for _, d := range p.BuildDefinition.ResolvedDependencies {
		if c := d.Digest["gitCommit"]; c != "" && strings.HasPrefix(strings.TrimPrefix(d.URI, "git+"), w.Repository) {
			b.Commit = c
			break
		}
	}
	if b.Repository == "" || b.Commit == "" {
		return Build{}, fmt.Errorf("the SLSA statement names no repository or commit")
	}
	return b, nil
}
