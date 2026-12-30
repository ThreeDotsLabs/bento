package agent

import (
	"encoding/json"
	"io"
	"net/http"
)

const OpenPath = "/open"

type OpenAsk struct {
	Claim  string `json:"claim"`
	Folder string `json:"folder"`
}

type OpenReply struct {
	Line string `json:"line"`
	Code int    `json:"code"`
}

func (r *Receiver) serveOpen(w http.ResponseWriter, req *http.Request) {
	if r.OnOpen == nil {
		http.Error(w, "bento is starting", http.StatusServiceUnavailable)
		return
	}
	var ask OpenAsk
	if err := json.NewDecoder(io.LimitReader(req.Body, 8<<10)).Decode(&ask); err != nil || ask.Folder == "" {
		http.Error(w, "want a claim and a folder", http.StatusBadRequest)
		return
	}
	line, code, ok := r.OnOpen(ask.Claim, ask.Folder)
	if !ok {
		http.Error(w, "not this bento's claim", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(OpenReply{Line: line, Code: code})
}
