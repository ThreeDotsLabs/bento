package remenv

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

type GitRequest struct {
	Dir    string    `json:"dir"`
	Args   []string  `json:"args"`
	Env    []string  `json:"env,omitempty"`
	Prefix string    `json:"prefix"`
	Asked  bool      `json:"asked,omitempty"`
	Stdout io.Writer `json:"-"`
}

func (r GitRequest) Encode() (string, error) {
	b, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

func DecodeGitRequest(word string) (GitRequest, error) {
	b, err := base64.StdEncoding.DecodeString(word)
	if err != nil {
		return GitRequest{}, errors.New("a git request is base64")
	}
	var r GitRequest
	if err := json.Unmarshal(b, &r); err != nil {
		return GitRequest{}, errors.New("a git request is JSON")
	}
	if err := r.Check(); err != nil {
		return GitRequest{}, err
	}
	return r, nil
}

func (r GitRequest) Check() error {
	if !strings.HasPrefix(r.Prefix, remEnvPathRoot) || strings.Count(strings.TrimPrefix(r.Prefix, remEnvPathRoot), "/") != 0 || r.Prefix == remEnvPathRoot {
		return errors.New("a git request's prefix is /bento-remote-environments/<id>")
	}
	return nil
}

var gitEnvSent = []string{
	"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_AUTHOR_DATE",
	"GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "GIT_COMMITTER_DATE",
	"GIT_INDEX_FILE", "GIT_OPTIONAL_LOCKS", "GIT_TERMINAL_PROMPT",
	"GIT_NO_LAZY_FETCH",
}

func GitEnv(env []string) []string {
	var out []string
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		for _, want := range gitEnvSent {
			if k == want {
				out = append(out, kv)
			}
		}
	}
	return out
}
