package diffimage

import "time"

type AttachmentPicture struct {
	Pic    Picture
	Video  bool
	Length time.Duration
	Size   int64
	Err    string
}
