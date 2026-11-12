package sigstore

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

func checkEntryBody(s signed) error {
	var body struct {
		APIVersion string `json:"apiVersion"`
		Kind       string `json:"kind"`
		Spec       struct {
			PayloadHash struct {
				Algorithm string `json:"algorithm"`
				Value     string `json:"value"`
			} `json:"payloadHash"`
			Signatures []struct {
				Signature []byte `json:"signature"`
				Verifier  []byte `json:"verifier"`
			} `json:"signatures"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(s.entry.CanonicalizedBody, &body); err != nil {
		return fmt.Errorf("the log entry's body isn't JSON: %w", err)
	}
	if body.Kind != "dsse" || body.APIVersion != "0.0.1" {
		return fmt.Errorf("the log entry's body is a %s %s entry, not the dsse 0.0.1 its bundle says", body.Kind, body.APIVersion)
	}
	sum := sha256.Sum256(s.payload)
	if ph := body.Spec.PayloadHash; ph.Algorithm != "sha256" || ph.Value != hex.EncodeToString(sum[:]) {
		return fmt.Errorf("the log entry is of another payload (%s %s)", ph.Algorithm, ph.Value)
	}
	if len(body.Spec.Signatures) != 1 {
		return fmt.Errorf("the log entry has %d signatures, not the envelope's one", len(body.Spec.Signatures))
	}
	es := body.Spec.Signatures[0]
	if !bytes.Equal(es.Signature, s.sig) {
		return fmt.Errorf("the log entry holds another signature than the envelope's")
	}
	block, _ := pem.Decode(es.Verifier)
	if block == nil || !bytes.Equal(block.Bytes, s.leaf.Raw) {
		return fmt.Errorf("the log entry names another certificate than the bundle's")
	}
	return nil
}

func checkInclusion(log Log, e tlogEntry) error {
	p := e.InclusionProof
	if p == nil {
		return fmt.Errorf("the log entry has no inclusion proof")
	}
	leaf := hashLeaf(e.CanonicalizedBody)
	root, err := rootFromPath(p.LogIndex, p.TreeSize, leaf, p.Hashes)
	if err != nil {
		return err
	}
	if !bytes.Equal(root, p.RootHash) {
		return fmt.Errorf("the inclusion proof leads to root %s, not the proof's %s",
			base64.StdEncoding.EncodeToString(root), base64.StdEncoding.EncodeToString(p.RootHash))
	}
	return checkCheckpoint(log, p.Checkpoint.Envelope, p.TreeSize, p.RootHash)
}

func hashLeaf(b []byte) []byte {
	h := sha256.Sum256(append([]byte{0}, b...))
	return h[:]
}

func hashChildren(l, r []byte) []byte {
	h := sha256.New()
	h.Write([]byte{1})
	h.Write(l)
	h.Write(r)
	return h.Sum(nil)
}

func rootFromPath(index, size int64, leaf []byte, path [][]byte) ([]byte, error) {
	if index < 0 || index >= size {
		return nil, fmt.Errorf("the inclusion proof's index %d isn't in a tree of %d", index, size)
	}
	fn, sn := index, size-1
	r := leaf
	for _, p := range path {
		if sn == 0 {
			return nil, fmt.Errorf("the inclusion proof is longer than a tree of %d needs", size)
		}
		if fn&1 == 1 || fn == sn {
			r = hashChildren(p, r)
			for fn&1 == 0 && fn != 0 {
				fn >>= 1
				sn >>= 1
			}
		} else {
			r = hashChildren(r, p)
		}
		fn >>= 1
		sn >>= 1
	}
	if sn != 0 {
		return nil, fmt.Errorf("the inclusion proof is shorter than a tree of %d needs", size)
	}
	return r, nil
}

func checkCheckpoint(log Log, note string, size int64, root []byte) error {
	text, sigs, ok := strings.Cut(note, "\n\n")
	if !ok {
		return fmt.Errorf("the checkpoint isn't a signed note")
	}
	text += "\n"
	lines := strings.Split(text, "\n")
	if len(lines) < 4 {
		return fmt.Errorf("the checkpoint has no size or root")
	}
	if lines[1] != strconv.FormatInt(size, 10) {
		return fmt.Errorf("the checkpoint is of a tree of %s, not the proof's %d", lines[1], size)
	}
	if lines[2] != base64.StdEncoding.EncodeToString(root) {
		return fmt.Errorf("the checkpoint's root %s isn't the proof's", lines[2])
	}
	key, ok := log.Key.(*ecdsa.PublicKey)
	if !ok {
		return fmt.Errorf("the log %s signs with a key bento doesn't check", log.URL)
	}
	u, err := url.Parse(log.URL)
	if err != nil {
		return fmt.Errorf("the log's address %q doesn't read", log.URL)
	}
	digest := sha256.Sum256([]byte(text))
	for _, line := range strings.Split(strings.TrimSuffix(sigs, "\n"), "\n") {
		name, b64, ok := strings.Cut(strings.TrimPrefix(line, "— "), " ")
		if !ok || !strings.HasPrefix(line, "— ") || name != u.Host {
			continue
		}
		sig, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || len(sig) < 5 || !bytes.Equal(sig[:4], log.ID[:4]) {
			continue
		}
		if ecdsa.VerifyASN1(key, digest[:], sig[4:]) {
			return nil
		}
		return fmt.Errorf("the checkpoint's signature doesn't check with %s's key", log.URL)
	}
	return fmt.Errorf("the checkpoint carries no signature of %s", log.URL)
}

func checkPromise(log Log, e tlogEntry) error {
	if e.InclusionPromise == nil {
		return fmt.Errorf("the log entry has no signed timestamp")
	}
	key, ok := log.Key.(*ecdsa.PublicKey)
	if !ok {
		return fmt.Errorf("the log %s signs with a key bento doesn't check", log.URL)
	}
	payload := fmt.Sprintf(`{"body":%q,"integratedTime":%d,"logID":%q,"logIndex":%d}`,
		base64.StdEncoding.EncodeToString(e.CanonicalizedBody), e.IntegratedTime, hex.EncodeToString(e.LogID.KeyID), e.LogIndex)
	sum := sha256.Sum256([]byte(payload))
	if !ecdsa.VerifyASN1(key, sum[:], e.InclusionPromise.SignedEntryTimestamp) {
		return fmt.Errorf("the log's signed timestamp doesn't check with %s's key", log.URL)
	}
	return nil
}

func keyIsECDSA(l Log) bool {
	_, ok := l.Key.(*ecdsa.PublicKey)
	return ok
}
