package sigstore

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/provenance"
)

type Verifier struct {
	Root *TrustedRoot
}

var _ provenance.Verifier = Verifier{}

var PublicGood = sync.OnceValue(func() Verifier {
	r, err := PublicGoodRoot()
	if err != nil {
		panic("sigstore: the pinned trusted root doesn't read: " + err.Error())
	}
	return Verifier{Root: r}
})

type Result struct {
	PredicateType string
	Identity      Identity
	LoggedAt      time.Time
	LogIndex      int64
}

func (v Verifier) Verify(_ context.Context, bundle []byte, d provenance.Digest, want provenance.Identity) error {
	_, err := v.Check(bundle, d, want)
	return err
}

func (v Verifier) Check(raw []byte, d provenance.Digest, want provenance.Identity) (Result, error) {
	s, err := parseBundle(raw)
	if err != nil {
		return Result{}, err
	}
	e := s.entry
	log, ok := findLog(v.Root.TLogs, e.LogID.KeyID)
	if !ok {
		return Result{}, provenance.NotChecked{Why: "its log entry is in a transparency log bento has no key for"}
	}
	if !keyIsECDSA(log) {
		return Result{}, provenance.NotChecked{Why: "its log entry is in Rekor v2 (" + log.URL + "), which bento doesn't check yet"}
	}
	if e.InclusionProof == nil {
		return Result{}, provenance.NotChecked{Why: "its log entry carries no inclusion proof"}
	}
	if k := e.KindVersion; k.Kind != "dsse" || k.Version != "0.0.1" {
		return Result{}, provenance.NotChecked{Why: "its log entry is a Rekor " + k.Kind + " " + k.Version + " entry, which bento doesn't check yet"}
	}

	if err := checkDSSE(s); err != nil {
		return Result{}, err
	}
	if err := checkEntryBody(s); err != nil {
		return Result{}, err
	}

	at := time.Unix(e.IntegratedTime, 0)
	if at.Before(s.leaf.NotBefore) || at.After(s.leaf.NotAfter) {
		return Result{}, fmt.Errorf("the log took the entry at %s, outside the certificate's validity (%s to %s)",
			at.UTC().Format(time.RFC3339), s.leaf.NotBefore.UTC().Format(time.RFC3339), s.leaf.NotAfter.UTC().Format(time.RFC3339))
	}
	if !log.Valid.Holds(at) {
		return Result{}, fmt.Errorf("the log took the entry at %s, outside its key's time", at.UTC().Format(time.RFC3339))
	}

	issuer, err := fulcioChain(v.Root, s.leaf, at)
	if err != nil {
		return Result{}, err
	}
	if err := checkSCT(v.Root, s.leaf, issuer); err != nil {
		return Result{}, err
	}

	id, err := identityOf(s.leaf)
	if err != nil {
		return Result{}, err
	}
	if err := matchIdentity(id, want); err != nil {
		return Result{}, err
	}

	if err := checkInclusion(log, e); err != nil {
		return Result{}, err
	}
	if err := checkPromise(log, e); err != nil {
		return Result{}, err
	}

	pt, err := checkSubject(s, d)
	if err != nil {
		return Result{}, err
	}
	return Result{PredicateType: pt, Identity: id, LoggedAt: at, LogIndex: e.LogIndex}, nil
}

func checkDSSE(s signed) error {
	key, ok := s.leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		return fmt.Errorf("the certificate's key is a %T, not ECDSA", s.leaf.PublicKey)
	}
	var h crypto.Hash
	switch key.Curve {
	case elliptic.P256():
		h = crypto.SHA256
	case elliptic.P384():
		h = crypto.SHA384
	default:
		return fmt.Errorf("the certificate's key is on %s, not P-256 or P-384", key.Curve.Params().Name)
	}
	pae := "DSSEv1 " + strconv.Itoa(len(s.payloadType)) + " " + s.payloadType + " " + strconv.Itoa(len(s.payload)) + " "
	hh := h.New()
	hh.Write([]byte(pae))
	hh.Write(s.payload)
	if !ecdsa.VerifyASN1(key, hh.Sum(nil), s.sig) {
		return fmt.Errorf("the envelope's signature doesn't check with the certificate's key")
	}
	return nil
}

func matchIdentity(id Identity, want provenance.Identity) error {
	if id.Issuer != GitHubIssuer {
		return fmt.Errorf("the certificate was issued to %q, not to a GitHub Actions workflow", id.Issuer)
	}
	if id.Repository != want.Repository {
		return fmt.Errorf("the certificate was issued to a workflow of %s, not of %s", id.Repository, want.Repository)
	}
	workflow := id.BuildConfig
	if workflow == "" {
		workflow = id.SAN
	}
	if !strings.HasPrefix(workflow, want.Repository+"/"+want.Workflow+"@") {
		return fmt.Errorf("the certificate was issued to %s, not to %s in %s", workflow, want.Workflow, want.Repository)
	}
	return nil
}

func checkSubject(s signed, d provenance.Digest) (string, error) {
	if s.payloadType != "application/vnd.in-toto+json" {
		return "", fmt.Errorf("the envelope holds %q, not an in-toto statement", s.payloadType)
	}
	var st struct {
		Type          string `json:"_type"`
		PredicateType string `json:"predicateType"`
		Subject       []struct {
			Digest map[string]string `json:"digest"`
		} `json:"subject"`
	}
	if err := json.Unmarshal(s.payload, &st); err != nil {
		return "", fmt.Errorf("the signed statement isn't JSON: %w", err)
	}
	if len(d.Value) == 0 {
		return "", fmt.Errorf("no digest to look for in the statement")
	}
	for _, sub := range st.Subject {
		got, err := hex.DecodeString(sub.Digest[d.Algorithm])
		if err == nil && bytes.Equal(got, d.Value) {
			return st.PredicateType, nil
		}
	}
	return "", fmt.Errorf("the signed statement doesn't name %s %s among its %d subjects", d.Algorithm, hex.EncodeToString(d.Value), len(st.Subject))
}
