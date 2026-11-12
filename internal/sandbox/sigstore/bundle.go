package sigstore

import (
	"crypto/x509"
	"encoding/json"
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/provenance"
)

var bundleTypes = map[string]bool{
	"application/vnd.dev.sigstore.bundle+json;version=0.1": true,
	"application/vnd.dev.sigstore.bundle+json;version=0.2": true,
	"application/vnd.dev.sigstore.bundle.v0.3+json":        true,
	"application/vnd.dev.sigstore.bundle+json;version=0.3": true,
}

type bundle struct {
	MediaType            string `json:"mediaType"`
	VerificationMaterial struct {
		Certificate *struct {
			RawBytes []byte `json:"rawBytes"`
		} `json:"certificate"`
		X509CertificateChain *struct {
			Certificates []struct {
				RawBytes []byte `json:"rawBytes"`
			} `json:"certificates"`
		} `json:"x509CertificateChain"`
		TLogEntries               []tlogEntry `json:"tlogEntries"`
		TimestampVerificationData struct {
			RFC3161Timestamps []json.RawMessage `json:"rfc3161Timestamps"`
		} `json:"timestampVerificationData"`
	} `json:"verificationMaterial"`
	DSSEEnvelope *struct {
		Payload     []byte `json:"payload"`
		PayloadType string `json:"payloadType"`
		Signatures  []struct {
			Sig []byte `json:"sig"`
		} `json:"signatures"`
	} `json:"dsseEnvelope"`
}

type tlogEntry struct {
	LogIndex int64 `json:"logIndex,string"`
	LogID    struct {
		KeyID []byte `json:"keyId"`
	} `json:"logId"`
	KindVersion struct {
		Kind    string `json:"kind"`
		Version string `json:"version"`
	} `json:"kindVersion"`
	IntegratedTime   int64 `json:"integratedTime,string"`
	InclusionPromise *struct {
		SignedEntryTimestamp []byte `json:"signedEntryTimestamp"`
	} `json:"inclusionPromise"`
	InclusionProof *struct {
		LogIndex   int64    `json:"logIndex,string"`
		RootHash   []byte   `json:"rootHash"`
		TreeSize   int64    `json:"treeSize,string"`
		Hashes     [][]byte `json:"hashes"`
		Checkpoint struct {
			Envelope string `json:"envelope"`
		} `json:"checkpoint"`
	} `json:"inclusionProof"`
	CanonicalizedBody []byte `json:"canonicalizedBody"`
}

type signed struct {
	payloadType string
	payload     []byte
	sig         []byte
	leaf        *x509.Certificate
	entry       tlogEntry
}

func parseBundle(raw []byte) (signed, error) {
	var b bundle
	if err := json.Unmarshal(raw, &b); err != nil {
		return signed{}, fmt.Errorf("the bundle isn't a Sigstore bundle's JSON: %w", err)
	}
	if !bundleTypes[b.MediaType] {
		return signed{}, fmt.Errorf("the bundle is %q, not a Sigstore bundle bento reads", b.MediaType)
	}
	env := b.DSSEEnvelope
	if env == nil {
		return signed{}, fmt.Errorf("the bundle signs no DSSE envelope (a bare message signature says nothing of a build)")
	}
	if len(env.Signatures) != 1 {
		return signed{}, fmt.Errorf("the envelope has %d signatures, not one", len(env.Signatures))
	}
	vm := b.VerificationMaterial
	var der []byte
	switch {
	case vm.Certificate != nil:
		der = vm.Certificate.RawBytes
	case vm.X509CertificateChain != nil && len(vm.X509CertificateChain.Certificates) > 0:
		der = vm.X509CertificateChain.Certificates[0].RawBytes
	default:
		return signed{}, fmt.Errorf("the bundle has no signing certificate (a bare public key isn't Fulcio's)")
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return signed{}, fmt.Errorf("the signing certificate doesn't read: %w", err)
	}
	if len(vm.TLogEntries) == 0 && len(vm.TimestampVerificationData.RFC3161Timestamps) > 0 {
		return signed{}, provenance.NotChecked{Why: "it is signed without Sigstore's public log, timed by a timestamp authority (GitHub's own Sigstore), which bento has no root for"}
	}
	if len(vm.TLogEntries) != 1 {
		return signed{}, fmt.Errorf("the bundle has %d transparency log entries, not one", len(vm.TLogEntries))
	}
	return signed{
		payloadType: env.PayloadType,
		payload:     env.Payload,
		sig:         env.Signatures[0].Sig,
		leaf:        leaf,
		entry:       vm.TLogEntries[0],
	}, nil
}
