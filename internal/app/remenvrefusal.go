package app

import (
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const untrusted = "a safety limit: bento treats what a remote environment sends as untrusted and won't fill This Mac's disk with it"

func capSize(n int64) string {
	return strings.Replace(core.SizeWords(n), ".0 GB", " GB", 1)
}

func whyTooBig() string {
	return "bento copies at most " + capSize(maxCopiedFile) + " of one file back from a remote environment, " + untrusted
}

func whyOverTotal() string {
	return "bento copies at most " + capSize(maxCopiedTotal) + " of one agent's conversations back from a remote environment, " + untrusted
}

func whyOverCount() string {
	return "bento copies at most " + strconv.Itoa(maxCopiedFiles) + " conversation files of one agent back from a remote environment, " + untrusted
}

const whyLink = "one of its files is a link, and bento copies no links from a remote environment: a link can point outside the conversation"

const whyName = "one of its files has a name bento doesn't write on This Mac: it takes only letters, digits, dots, dashes and underscores from a remote environment, so no name reaches outside its folder"

func whyNoFolder(harness string) string {
	return "bento has no folder on This Mac to copy " + harness + "'s conversations from a remote environment to"
}

func whyCapped(c copyCapped) string {
	if c.why != "" {
		return c.why
	}
	return c.words
}

func whyNotItsKind(c remEnvCopy) string {
	return "bento copies only " + c.harness() + "'s conversation files from a remote environment, and this one isn't laid out as one"
}

func skippedWhy(fi remenv.FileInfo) string {
	switch {
	case !remEnvFileName.MatchString(fi.Name):
		return whyName
	case !fi.Mode.IsRegular():
		return whyLink
	case fi.Size > maxCopiedFile:
		return whyTooBig()
	}
	return ""
}
