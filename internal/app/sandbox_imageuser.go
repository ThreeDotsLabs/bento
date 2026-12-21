package app

import (
	"encoding/json"
	"log"
	"path/filepath"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const imageUsersFile = "image-users.json"

const maxImageUsers = 64

type imageUserKept struct {
	Key string         `json:"key"`
	Who sandbox.Whoami `json:"who"`
}

func imageUserKey(id, user, helperVolume string) string {
	return id + "\x00" + user + "\x00" + helperVolume
}

func (a *App) imageUserOf(key string) (sandbox.Whoami, bool) {
	a.sbx.mu.Lock()
	defer a.sbx.mu.Unlock()
	if !a.sbx.whoRead {
		a.sbx.whoRead = true
		a.sbx.whoKept = a.readImageUsers()
		if a.sbx.who == nil {
			a.sbx.who = map[string]sandbox.Whoami{}
		}
		for _, k := range a.sbx.whoKept {
			a.sbx.who[k.Key] = k.Who
		}
	}
	w, ok := a.sbx.who[key]
	return w, ok
}

func (a *App) keepImageUser(key string, w sandbox.Whoami, keep bool) {
	a.sbx.mu.Lock()
	if a.sbx.who == nil {
		a.sbx.who = map[string]sandbox.Whoami{}
	}
	a.sbx.who[key] = w
	if !keep {
		a.sbx.mu.Unlock()
		return
	}
	kept := slices.DeleteFunc(a.sbx.whoKept, func(k imageUserKept) bool { return k.Key == key })
	kept = append(kept, imageUserKept{Key: key, Who: w})
	if len(kept) > maxImageUsers {
		kept = kept[len(kept)-maxImageUsers:]
	}
	a.sbx.whoKept = kept
	b, err := json.Marshal(kept)
	a.sbx.mu.Unlock()
	if err == nil {
		a.sbx.whoWrite.Lock()
		err = a.writeImageUsers(b)
		a.sbx.whoWrite.Unlock()
	}
	if err != nil {
		log.Printf("sandbox: who runs in the image isn't kept for the next run: %v", err)
	}
}

func (a *App) readImageUsers() []imageUserKept {
	b, err := a.Files.ReadFile(filepath.Join(a.sandboxCache(), imageUsersFile))
	if err != nil {
		return nil
	}
	var kept []imageUserKept
	if err := json.Unmarshal(b, &kept); err != nil {
		log.Printf("sandbox: %s unreadable, asked again: %v", imageUsersFile, err)
		return nil
	}
	return slices.DeleteFunc(kept, func(k imageUserKept) bool { return k.Who.UID == 0 || k.Who.Home == "" })
}

func (a *App) writeImageUsers(b []byte) error {
	dir := a.sandboxCache()
	if err := a.Files.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	r, err := files.OpenFenced(a.Files, dir)
	if err != nil {
		return err
	}
	defer r.Close()
	return files.Replace(r, imageUsersFile, b, 0o600)
}
