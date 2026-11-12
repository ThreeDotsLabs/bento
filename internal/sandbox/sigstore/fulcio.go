package sigstore

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

const GitHubIssuer = "https://token.actions.githubusercontent.com"

var (
	oidIssuerV1         = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 1}
	oidIssuer           = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 8}
	oidSourceRepository = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 12}
	oidSourceDigest     = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 13}
	oidSourceRef        = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 14}
	oidBuildConfig      = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 18}
	oidBuildTrigger     = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 20}
	oidRunInvocation    = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 21}
	oidSCTList          = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 11129, 2, 4, 2}
)

type Identity struct {
	Issuer      string
	SAN         string
	Repository  string
	Ref         string
	Commit      string
	BuildConfig string
	Trigger     string
	RunURL      string
}

func identityOf(c *x509.Certificate) (Identity, error) {
	var id Identity
	if len(c.URIs) > 0 {
		id.SAN = c.URIs[0].String()
	}
	for _, e := range c.Extensions {
		var dst *string
		switch {
		case e.Id.Equal(oidIssuerV1):
			if id.Issuer == "" {
				id.Issuer = string(e.Value)
			}
			continue
		case e.Id.Equal(oidIssuer):
			dst = &id.Issuer
		case e.Id.Equal(oidSourceRepository):
			dst = &id.Repository
		case e.Id.Equal(oidSourceDigest):
			dst = &id.Commit
		case e.Id.Equal(oidSourceRef):
			dst = &id.Ref
		case e.Id.Equal(oidBuildConfig):
			dst = &id.BuildConfig
		case e.Id.Equal(oidBuildTrigger):
			dst = &id.Trigger
		case e.Id.Equal(oidRunInvocation):
			dst = &id.RunURL
		default:
			continue
		}
		var s string
		if rest, err := asn1.Unmarshal(e.Value, &s); err != nil || len(rest) > 0 {
			return Identity{}, fmt.Errorf("the certificate's extension %s isn't a string", e.Id)
		}
		*dst = s
	}
	return id, nil
}

func fulcioChain(root *TrustedRoot, leaf *x509.Certificate, at time.Time) (*x509.Certificate, error) {
	var last error
	for _, ca := range root.CAs {
		if !ca.Valid.Holds(at) {
			continue
		}
		roots, inter := x509.NewCertPool(), x509.NewCertPool()
		roots.AddCert(ca.Chain[len(ca.Chain)-1])
		for _, c := range ca.Chain[:len(ca.Chain)-1] {
			inter.AddCert(c)
		}
		chains, err := leaf.Verify(x509.VerifyOptions{
			Roots:         roots,
			Intermediates: inter,
			CurrentTime:   at,
			KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
		})
		if err != nil {
			last = err
			continue
		}
		return chains[0][1], nil
	}
	if last == nil {
		return nil, fmt.Errorf("no Fulcio CA in the trusted root issued at %s", at.UTC().Format(time.RFC3339))
	}
	return nil, fmt.Errorf("the signing certificate isn't Fulcio's: %w", last)
}

func checkSCT(root *TrustedRoot, leaf, issuer *x509.Certificate) error {
	scts, err := embeddedSCTs(leaf)
	if err != nil {
		return err
	}
	tbs, err := precertTBS(leaf.RawTBSCertificate)
	if err != nil {
		return err
	}
	issuerKey := sha256.Sum256(issuer.RawSubjectPublicKeyInfo)
	var why []string
	for _, s := range scts {
		log, ok := findLog(root.CTLogs, s.logID)
		if !ok {
			why = append(why, "an SCT from a CT log not in the trusted root")
			continue
		}
		at := time.UnixMilli(int64(s.timestamp))
		if !log.Valid.Holds(at) {
			why = append(why, fmt.Sprintf("an SCT from %s at %s, outside its key's time", log.URL, at.UTC().Format(time.RFC3339)))
			continue
		}
		var m bytes.Buffer
		m.Write([]byte{0, 0})
		m.Write(binary.BigEndian.AppendUint64(nil, s.timestamp))
		m.Write([]byte{0, 1})
		m.Write(issuerKey[:])
		m.Write([]byte{byte(len(tbs) >> 16), byte(len(tbs) >> 8), byte(len(tbs))})
		m.Write(tbs)
		m.Write(binary.BigEndian.AppendUint16(nil, uint16(len(s.extensions))))
		m.Write(s.extensions)
		key, ok := log.Key.(*ecdsa.PublicKey)
		if !ok || s.hashAlg != 4 || s.sigAlg != 3 {
			why = append(why, "an SCT signed in a way bento doesn't check")
			continue
		}
		sum := sha256.Sum256(m.Bytes())
		if ecdsa.VerifyASN1(key, sum[:], s.sig) {
			return nil
		}
		why = append(why, "an SCT whose signature doesn't check with "+log.URL+"'s key")
	}
	return fmt.Errorf("no certificate transparency log vouches for the certificate: %s", strings.Join(why, "; "))
}

type sct struct {
	logID      []byte
	timestamp  uint64
	extensions []byte
	hashAlg    byte
	sigAlg     byte
	sig        []byte
}

func embeddedSCTs(c *x509.Certificate) ([]sct, error) {
	var raw []byte
	for _, e := range c.Extensions {
		if e.Id.Equal(oidSCTList) {
			if _, err := asn1.Unmarshal(e.Value, &raw); err != nil {
				return nil, fmt.Errorf("the certificate's SCT list doesn't read: %w", err)
			}
		}
	}
	if raw == nil {
		return nil, fmt.Errorf("the certificate carries no SCT: no certificate transparency log has seen it")
	}
	bad := fmt.Errorf("the certificate's SCT list doesn't read")
	list, rest, ok := take16(raw)
	if !ok || len(rest) > 0 {
		return nil, bad
	}
	var out []sct
	for len(list) > 0 {
		var one []byte
		if one, list, ok = take16(list); !ok || len(one) < 1+32+8 || one[0] != 0 {
			return nil, bad
		}
		s := sct{logID: one[1:33], timestamp: binary.BigEndian.Uint64(one[33:41])}
		r := one[41:]
		if s.extensions, r, ok = take16(r); !ok || len(r) < 2 {
			return nil, bad
		}
		s.hashAlg, s.sigAlg = r[0], r[1]
		if s.sig, r, ok = take16(r[2:]); !ok || len(r) > 0 {
			return nil, bad
		}
		out = append(out, s)
	}
	return out, nil
}

func take16(b []byte) (v, rest []byte, ok bool) {
	if len(b) < 2 {
		return nil, nil, false
	}
	n := int(binary.BigEndian.Uint16(b))
	if len(b) < 2+n {
		return nil, nil, false
	}
	return b[2 : 2+n], b[2+n:], true
}

func precertTBS(tbs []byte) ([]byte, error) {
	bad := func(err error) ([]byte, error) {
		return nil, fmt.Errorf("the certificate's body doesn't read for its SCT: %w", err)
	}
	var seq asn1.RawValue
	if _, err := asn1.Unmarshal(tbs, &seq); err != nil {
		return bad(err)
	}
	var fields []byte
	for rest := seq.Bytes; len(rest) > 0; {
		var f asn1.RawValue
		var err error
		if rest, err = asn1.Unmarshal(rest, &f); err != nil {
			return bad(err)
		}
		if f.Class != asn1.ClassContextSpecific || f.Tag != 3 {
			fields = append(fields, f.FullBytes...)
			continue
		}
		var exts asn1.RawValue
		if _, err := asn1.Unmarshal(f.Bytes, &exts); err != nil {
			return bad(err)
		}
		var kept []byte
		for er := exts.Bytes; len(er) > 0; {
			var e asn1.RawValue
			if er, err = asn1.Unmarshal(er, &e); err != nil {
				return bad(err)
			}
			var ext pkix.Extension
			if _, err := asn1.Unmarshal(e.FullBytes, &ext); err != nil {
				return bad(err)
			}
			if !ext.Id.Equal(oidSCTList) {
				kept = append(kept, e.FullBytes...)
			}
		}
		seqDER, err := asn1.Marshal(asn1.RawValue{Tag: asn1.TagSequence, IsCompound: true, Bytes: kept})
		if err != nil {
			return bad(err)
		}
		wrapped, err := asn1.Marshal(asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 3, IsCompound: true, Bytes: seqDER})
		if err != nil {
			return bad(err)
		}
		fields = append(fields, wrapped...)
	}
	out, err := asn1.Marshal(asn1.RawValue{Tag: asn1.TagSequence, IsCompound: true, Bytes: fields})
	if err != nil {
		return bad(err)
	}
	return out, nil
}

func findLog(logs []Log, id []byte) (Log, bool) {
	for _, l := range logs {
		if bytes.Equal(l.ID, id) {
			return l, true
		}
	}
	return Log{}, false
}
