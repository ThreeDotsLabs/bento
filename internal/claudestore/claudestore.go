package claudestore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const serviceBase = "Claude Code-credentials"

type Found struct {
	Secret, Stderr []byte
	Code           int
	Err            error
}

type Keychain interface {
	Find(account, service string) Found
}

const (
	CodeNoItem                = 44
	CodeInteractionNotAllowed = 36
	CodeAuthFailed            = 51
	CodeUserCanceled          = 128
)

type Kind int

const (
	KindNone Kind = iota
	NoItem
	Locked
	Denied
	Other
)

type Place struct {
	Service, Account string
	File             string
}

func (p Place) Keychain() bool { return p.Service != "" }

func (p Place) String() string {
	if p.Keychain() {
		return "the Keychain item “" + p.Service + "”"
	}
	return p.File
}

type SignIn struct {
	JSON  []byte
	Place Place
}

type Error struct {
	Kind  Kind
	Place Place
	Why   string
}

func (e *Error) Error() string {
	if e.Kind == NoItem {
		return "Claude Code isn't signed in on this Mac"
	}
	if !e.Place.Keychain() {
		return "bento couldn't read Claude Code's sign-in from " + e.Place.File + ": " + e.Why
	}
	return "bento couldn't read Claude Code's sign-in from the Keychain: " + e.Why
}

type Env interface {
	Getenv(key string) string
	LookupEnv(key string) (string, bool)
	UserHomeDir() (string, error)
}

type Store struct {
	Files    files.FS
	Keychain Keychain
}

func (s Store) Read() (SignIn, error) {
	file := Place{File: CredentialsFile(s.Files)}
	if s.Keychain == nil {
		return s.readFile(file)
	}
	at := Place{Service: Service(s.Files), Account: Account(s.Files)}
	f := s.Keychain.Find(at.Account, at.Service)
	switch {
	case f.Code == 0 && f.Err == nil && strings.TrimSpace(string(f.Secret)) == "":
		return SignIn{}, &Error{Kind: NoItem, Place: at}
	case f.Code == 0 && f.Err == nil:
		b, err := s.withOverflow(at, []byte(strings.TrimSpace(string(f.Secret))))
		if err != nil {
			return SignIn{}, err
		}
		return SignIn{JSON: b, Place: at}, nil
	case f.Code == CodeNoItem:
		return s.readFile(file)
	}
	return SignIn{}, keychainError(at, f)
}

func (s Store) readFile(at Place) (SignIn, error) {
	b, err := s.Files.ReadFile(at.File)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return SignIn{}, &Error{Kind: NoItem, Place: at}
		}
		return SignIn{}, &Error{Kind: Other, Place: at, Why: err.Error()}
	}
	return SignIn{JSON: b, Place: at}, nil
}

func keychainError(at Place, f Found) error {
	why := ""
	if line := strings.TrimSpace(firstLine(string(f.Stderr))); line != "" {
		why = strings.TrimSpace(line[strings.LastIndex(line, ":")+1:])
	} else if f.Code >= 0 && f.Err == nil || f.Code > 0 {
		why = fmt.Sprintf("security ended with code %d", f.Code)
	} else if f.Err != nil {
		why = f.Err.Error()
	}
	return &Error{Kind: kindOf(f.Code, string(f.Stderr)), Place: at, Why: why}
}

func kindOf(code int, stderr string) Kind {
	switch code {
	case CodeNoItem:
		return NoItem
	case CodeInteractionNotAllowed:
		return Locked
	case CodeAuthFailed, CodeUserCanceled:
		return Denied
	}
	t := strings.ToLower(stderr)
	switch {
	case strings.Contains(t, "could not be found"):
		return NoItem
	case strings.Contains(t, "interaction is not allowed"), strings.Contains(t, "locked"):
		return Locked
	case strings.Contains(t, "cancel"), strings.Contains(t, "passphrase"), strings.Contains(t, "authorization"):
		return Denied
	}
	return Other
}

func KindOf(err error) Kind {
	if err == nil {
		return KindNone
	}
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return Other
}

func PlaceOf(err error) Place {
	var e *Error
	if errors.As(err, &e) {
		return e.Place
	}
	return Place{}
}

type overflow struct {
	Slot string `json:"slot"`
	Key  string `json:"key"`
}

func (s Store) withOverflow(at Place, item []byte) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(item, &fields); err != nil || fields == nil {
		return item, nil
	}
	raw, ok := fields["keychainOverflow"]
	if !ok {
		return item, nil
	}
	delete(fields, "keychainOverflow")
	var p overflow
	if json.Unmarshal(raw, &p) == nil && (p.Slot == "a" || p.Slot == "b") && p.Key != "" {
		f := s.Keychain.Find(at.Account, at.Service+"-overflow-"+p.Slot)
		if f.Code == 0 && f.Err == nil {
			if sections, ok := openOverflow(p.Key, strings.TrimSpace(string(f.Secret))); ok {
				for k, v := range sections {
					if _, has := fields[k]; !has {
						fields[k] = v
					}
				}
			}
		}
	}
	return json.Marshal(fields)
}

func openOverflow(key64, sealed64 string) (map[string]json.RawMessage, bool) {
	key, err := base64.StdEncoding.DecodeString(key64)
	if err != nil || len(key) != 32 {
		return nil, false
	}
	sealed, err := base64.StdEncoding.DecodeString(sealed64)
	if err != nil || len(sealed) < 12+16 {
		return nil, false
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, false
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, false
	}
	plain, err := gcm.Open(nil, sealed[:12], sealed[12:], nil)
	if err != nil {
		return nil, false
	}
	var sections map[string]json.RawMessage
	if json.Unmarshal(plain, &sections) != nil {
		return nil, false
	}
	return sections, true
}

func Seal(key []byte, nonce []byte, sections []byte) string {
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(append([]byte{}, nonce...), nonce, sections, nil))
}

func ConfigDir(env Env) string {
	dir := env.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, _ := env.UserHomeDir()
		dir = filepath.Join(home, ".claude")
	}
	return norm.NFC.String(dir)
}

func storeDir(env Env) (dir string, hashed bool) {
	if d, ok := env.LookupEnv("CLAUDE_SECURESTORAGE_CONFIG_DIR"); ok {
		if d == "" {
			home, _ := env.UserHomeDir()
			return norm.NFC.String(filepath.Join(home, ".claude")), false
		}
		return norm.NFC.String(d), true
	}
	return ConfigDir(env), env.Getenv("CLAUDE_CONFIG_DIR") != ""
}

func Service(env Env) string {
	dir, hashed := storeDir(env)
	if !hashed {
		return serviceBase
	}
	return ServiceOf(dir)
}

func ServiceOf(dir string) string {
	sum := sha256.Sum256([]byte(dir))
	return serviceBase + "-" + hex.EncodeToString(sum[:])[:8]
}

func CredentialsFile(env Env) string {
	dir, _ := storeDir(env)
	return filepath.Join(dir, ".credentials.json")
}

var plainUser = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

func Account(env Env) string {
	name := env.Getenv("USER")
	if name == "" {
		if u, err := user.Current(); err == nil {
			name = u.Username
		}
	}
	if !plainUser.MatchString(name) {
		return "claude-code-user"
	}
	return name
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
