package gitdiff

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"sync/atomic"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

var recordKey atomic.Pointer[[]byte]

func SetRecordKey(key []byte) {
	if len(key) == 0 {
		recordKey.Store(nil)
		return
	}
	k := append([]byte(nil), key...)
	recordKey.Store(&k)
}

type RecordLedger interface {
	Keep(nonce string) error
	Live(nonce string) bool
	Drop(nonce string)
}

var recordLedger atomic.Pointer[RecordLedger]

func SetRecordLedger(l RecordLedger) {
	if l == nil {
		recordLedger.Store(nil)
		return
	}
	recordLedger.Store(&l)
}

func ledger() RecordLedger {
	if l := recordLedger.Load(); l != nil {
		return *l
	}
	return nil
}

func newNonce() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func recordPlace(root files.Root, gitDir string) string {
	id := ""
	if fi, err := root.Lstat("."); err == nil {
		id = files.IDOf(fi)
	}
	return filepath.Clean(gitDir) + "\x00" + id
}

func sealOf(place string, text []byte) string {
	k := recordKey.Load()
	if k == nil {
		return ""
	}
	m := hmac.New(sha256.New, *k)
	m.Write([]byte("bento record\x00"))
	m.Write([]byte(place))
	m.Write([]byte{0})
	m.Write(text)
	return hex.EncodeToString(m.Sum(nil))
}

func sealed(place string, text []byte, seal string) bool {
	want := sealOf(place, text)
	if want == "" {
		return true
	}
	return hmac.Equal([]byte(want), []byte(seal))
}
