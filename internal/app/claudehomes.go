package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

var claudeKeptApart = map[string]bool{".claude.json": true, ".credentials.json": true, "backups": true}

var claudeIdentityKeys = []string{
	"oauthAccount", "primaryApiKey",
	"connectorFileSendsAllowedV1", "managedSettingsNoticeSeenOrg", "trainingConsentSettledAt", "firstWeek",
	"additionalModelOptionsCache", "additionalModelOptionsAnsweredAt", "additionalModelCostsCache", "modelAccessCache",
	"orgModelDefaultCache", "codeReviewOffer", "codeReviewOffOrgUuid", "cachedArtifactRoster", "artifactRosterDenied",
	"lastSeenOrgDefaultUpdatedAt", "clientDataCache", "clientDataCacheSlots", "autoCompactWindowsCache",
	"cachedUsageUtilization", "metricsStatusCache", "metricsStatusCacheByPrincipal", "githubWebConnectionStatusCache",
	"unusedLimitResetStatusCache", "apiCreditLinkStatusCache", "promoCreditCheck", "startupPrefetchedAt",
}

func (a *App) claudeHomeOf(id core.ID) (string, error) {
	if a.Accounts.ClaudeHomes == "" {
		return "", errors.New("Claude accounts' folders are off in this world")
	}
	mac, err := a.macClaudeHome()
	if err != nil {
		return "", fmt.Errorf("finding ~/.claude: %w", err)
	}
	home := filepath.Join(a.Accounts.ClaudeHomes, string(id))
	a.takeFileBack(filepath.Join(home, claudeBack.file), claudeBack)
	return home, composeClaudeHome(a.Files, mac, a.macClaudeJSON(), home)
}

func (a *App) claudeSessionsOf(id core.ID) (string, error) {
	if a.Accounts.ClaudeSessions == "" {
		return "", errors.New("Claude accounts' session folders are off in this world")
	}
	dir := filepath.Join(a.Accounts.ClaudeSessions, string(id))
	if err := privateFolder(a.Files, dir); err != nil {
		return "", fmt.Errorf("making the session folder of the sandboxes on this Mac: %w", err)
	}
	return dir, nil
}

func (a *App) macClaudeJSON() string {
	if dir := a.Files.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return filepath.Join(dir, ".claude.json")
	}
	home, _ := a.Files.UserHomeDir()
	return filepath.Join(home, ".claude.json")
}

func privateFolder(fsys files.FS, dir string) error {
	if err := fsys.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	r, rel, err := inOwn(fsys, dir)
	if err != nil {
		return err
	}
	defer r.Close()
	return privateIn(r, rel)
}

func privateIn(r files.Root, rel string) error {
	if st, err := r.Lstat(rel); err == nil && st.Mode()&os.ModeSymlink != 0 {
		if err := r.Remove(rel); err != nil {
			return err
		}
	}
	if err := r.MkdirAll(rel, 0o700); err != nil {
		return err
	}
	return files.ChmodIn(r, rel, 0o700)
}

func composeClaudeHome(fsys files.FS, macDir, macJSON, home string) error {
	if err := fsys.MkdirAll(filepath.Dir(home), 0o755); err != nil {
		return fmt.Errorf("making an account's Claude folder: %w", err)
	}
	r, rel, err := inOwn(fsys, home)
	if err != nil {
		return fmt.Errorf("making an account's Claude folder: %w", err)
	}
	defer r.Close()
	if err := privateIn(r, rel); err != nil {
		return fmt.Errorf("making an account's Claude folder: %w", err)
	}
	if err := dropDeadLinks(fsys, r, macDir, rel); err != nil {
		return err
	}
	entries, err := fsys.ReadDir(macDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("reading %s: %w", macDir, err)
	}
	for _, e := range entries {
		name := e.Name()
		if claudeKeptApart[name] || strings.HasSuffix(name, ".lock") {
			continue
		}
		src, dst := filepath.Join(macDir, name), filepath.Join(rel, name)
		if _, err := r.Lstat(dst); err == nil {
			continue
		}
		if _, err := fsys.Stat(src); err != nil {
			continue
		}
		if err := r.Symlink(src, dst); err != nil {
			return fmt.Errorf("linking %s into an account's Claude folder: %w", name, err)
		}
	}
	return seedClaudeJSON(fsys, macJSON, r, filepath.Join(rel, ".claude.json"))
}

func dropDeadLinks(fsys files.FS, r files.Root, macDir, home string) error {
	entries, err := files.ReadDirIn(r, home)
	if err != nil {
		return fmt.Errorf("reading an account's Claude folder: %w", err)
	}
	for _, e := range entries {
		if e.Type()&fs.ModeSymlink == 0 {
			continue
		}
		link := filepath.Join(home, e.Name())
		target, err := files.ReadlinkIn(r, link)
		if err != nil || filepath.Dir(target) != macDir {
			continue
		}
		if _, err := fsys.Lstat(target); errors.Is(err, fs.ErrNotExist) {
			if err := r.Remove(link); err != nil {
				return fmt.Errorf("removing the link of %s, gone from %s: %w", e.Name(), macDir, err)
			}
		}
	}
	return nil
}

func seedClaudeJSON(fsys files.FS, from string, r files.Root, to string) error {
	if _, err := r.Lstat(to); err == nil {
		return nil
	}
	b, err := fsys.ReadFile(from)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		b = nil
	case err != nil:
		return fmt.Errorf("reading %s to seed an account's: %w", from, err)
	}
	seeded, err := withoutIdentity(b)
	if err != nil {
		return fmt.Errorf("seeding an account's .claude.json from %s: %w", from, err)
	}
	f, err := r.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err == nil {
		_, err = f.Write(seeded)
		err = errors.Join(err, f.Close())
	}
	if err != nil {
		return fmt.Errorf("writing an account's .claude.json: %w", err)
	}
	return nil
}

func withoutIdentity(b []byte) ([]byte, error) {
	m, err := claudeJSONFields(b)
	if err != nil {
		return nil, err
	}
	for _, k := range claudeIdentityKeys {
		delete(m, k)
	}
	return json.MarshalIndent(m, "", "  ")
}

func withSignIn(b []byte, r core.SignInReading) ([]byte, error) {
	m, err := claudeJSONFields(b)
	if err != nil {
		return nil, err
	}
	if !r.SignedIn {
		delete(m, "oauthAccount")
		return json.MarshalIndent(m, "", "  ")
	}
	var account map[string]json.RawMessage
	if raw, ok := m["oauthAccount"]; ok {
		_ = json.Unmarshal(raw, &account)
	}
	if !sameClaudeAccount(account, r) {
		account = map[string]json.RawMessage{}
	}
	set := func(k, v string) {
		if v != "" {
			account[k], _ = json.Marshal(v)
		}
	}
	set("emailAddress", r.Email)
	set("organizationUuid", r.OrgID)
	set("organizationName", r.OrgName)
	if m["oauthAccount"], err = json.Marshal(account); err != nil {
		return nil, err
	}
	return json.MarshalIndent(m, "", "  ")
}

func sameClaudeAccount(account map[string]json.RawMessage, r core.SignInReading) bool {
	var email, org string
	_ = json.Unmarshal(account["emailAddress"], &email)
	_ = json.Unmarshal(account["organizationUuid"], &org)
	return account != nil && email == r.Email && org == r.OrgID
}

func claudeJSONFields(b []byte) (map[string]json.RawMessage, error) {
	m := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(b)) == 0 {
		return m, nil
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("it isn't a JSON object: %w", err)
	}
	if m == nil {
		m = map[string]json.RawMessage{}
	}
	return m, nil
}
