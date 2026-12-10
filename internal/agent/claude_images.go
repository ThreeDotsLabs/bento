package agent

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
)

type ClaudeImage struct {
	N      int
	Offset int64
	Len    int
	Index  int
}

type claudeImageLine struct {
	Type          string `json:"type"`
	ImagePasteIDs []int  `json:"imagePasteIds"`
	Message       struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type claudeBlock struct {
	Type   string `json:"type"`
	Source struct {
		Type string `json:"type"`
		Data string `json:"data"`
	} `json:"source"`
}

var imagePasteIDsKey = []byte(`"imagePasteIds"`)

func ClaudeImages(data []byte, base int64) (found []ClaudeImage, read int64) {
	at := 0
	for {
		end := bytes.IndexByte(data[at:], '\n')
		if end < 0 {
			return found, base + int64(at)
		}
		line := data[at : at+end]
		if bytes.Contains(line, imagePasteIDsKey) {
			found = append(found, imagesOfLine(line, base+int64(at))...)
		}
		at += end + 1
	}
}

func imagesOfLine(line []byte, offset int64) []ClaudeImage {
	var l claudeImageLine
	if json.Unmarshal(line, &l) != nil || l.Type != "user" {
		return nil
	}
	var blocks []claudeBlock
	if json.Unmarshal(l.Message.Content, &blocks) != nil {
		return nil
	}
	var out []ClaudeImage
	i := 0
	for _, b := range blocks {
		if b.Type != "image" {
			continue
		}
		if i >= len(l.ImagePasteIDs) {
			break
		}
		out = append(out, ClaudeImage{N: l.ImagePasteIDs[i], Offset: offset, Len: len(line), Index: i})
		i++
	}
	return out
}

func ClaudeImageIn(line []byte, index int) ([]byte, error) {
	var l claudeImageLine
	if err := json.Unmarshal(line, &l); err != nil {
		return nil, fmt.Errorf("reading claude's conversation line: %w", err)
	}
	var blocks []claudeBlock
	if err := json.Unmarshal(l.Message.Content, &blocks); err != nil {
		return nil, fmt.Errorf("reading claude's conversation line's message: %w", err)
	}
	i := 0
	for _, b := range blocks {
		if b.Type != "image" {
			continue
		}
		if i == index {
			if b.Source.Type != "base64" {
				return nil, fmt.Errorf("claude's picture %d is kept as %q, not in the conversation", index+1, b.Source.Type)
			}
			return base64.StdEncoding.DecodeString(b.Source.Data)
		}
		i++
	}
	return nil, fmt.Errorf("claude's conversation line has no picture %d", index+1)
}
