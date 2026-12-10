package said

import "strings"

func Split(sentence string) (bentos, programs string) {
	at := strings.Index(sentence, " said: ")
	if at < 0 {
		return sentence, ""
	}
	stop := strings.LastIndex(sentence[:at], ". ")
	if stop < 0 {
		return "", sentence
	}
	return sentence[:stop+1], sentence[stop+2:]
}
