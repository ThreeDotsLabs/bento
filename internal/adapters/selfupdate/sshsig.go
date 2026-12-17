package selfupdate

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/release"
	"golang.org/x/crypto/ssh"
)

func ReleaseVerifier(sums, sig []byte) error {
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(release.SigningKey))
	if err != nil {
		return err
	}
	return VerifySSHSig(key, release.SigningNamespace, sums, sig)
}

func VerifySSHSig(allowed ssh.PublicKey, namespace string, msg, armored []byte) error {
	const begin, end = "-----BEGIN SSH SIGNATURE-----", "-----END SSH SIGNATURE-----"
	text := string(armored)
	i, j := strings.Index(text, begin), strings.Index(text, end)
	if i < 0 || j < i {
		return errors.New("the signature is not an SSH signature")
	}
	blob, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text[i+len(begin):j]), ""))
	if err != nil {
		return fmt.Errorf("the signature is not base64: %w", err)
	}
	const magic = "SSHSIG"
	if !bytes.HasPrefix(blob, []byte(magic)) {
		return errors.New("the signature has no SSHSIG header")
	}
	var s struct {
		Version   uint32
		PublicKey []byte
		Namespace string
		Reserved  string
		Hash      string
		Signature []byte
	}
	if err := ssh.Unmarshal(blob[len(magic):], &s); err != nil {
		return fmt.Errorf("reading the signature: %w", err)
	}
	if s.Version != 1 {
		return fmt.Errorf("signature version %d is not known", s.Version)
	}
	if s.Namespace != namespace {
		return fmt.Errorf("the signature is made for %q, not %q", s.Namespace, namespace)
	}
	key, err := ssh.ParsePublicKey(s.PublicKey)
	if err != nil {
		return fmt.Errorf("reading the signature's key: %w", err)
	}
	if !bytes.Equal(key.Marshal(), allowed.Marshal()) {
		return errors.New("the signature is made with another key")
	}
	var digest []byte
	switch s.Hash {
	case "sha512":
		h := sha512.Sum512(msg)
		digest = h[:]
	case "sha256":
		h := sha256.Sum256(msg)
		digest = h[:]
	default:
		return fmt.Errorf("hash %q is not known", s.Hash)
	}
	var sig ssh.Signature
	if err := ssh.Unmarshal(s.Signature, &sig); err != nil {
		return fmt.Errorf("reading the signature: %w", err)
	}
	signed := append([]byte(magic), ssh.Marshal(struct {
		Namespace, Reserved, Hash string
		Digest                    []byte
	}{s.Namespace, s.Reserved, s.Hash, digest})...)
	if err := key.Verify(signed, &sig); err != nil {
		return fmt.Errorf("the checksums don't match their signature: %w", err)
	}
	return nil
}
