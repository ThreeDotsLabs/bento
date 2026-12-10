package remenvapi

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"

	"google.golang.org/protobuf/proto"
)

const StreamMagic = "BNTO\x01"

const MaxFrame = 4 << 20

func WriteFrame(w io.Writer, m proto.Message) error {
	size := proto.Size(m)
	if size > MaxFrame {
		return fmt.Errorf("a frame of %d bytes is over %d", size, MaxFrame)
	}
	bp := frameBuf(binary.MaxVarintLen64 + size)
	defer framePool.Put(bp)
	b := binary.AppendUvarint((*bp)[:0], uint64(size))
	b, err := proto.MarshalOptions{UseCachedSize: true}.MarshalAppend(b, m)
	if err != nil {
		return err
	}
	*bp = b
	_, err = w.Write(b)
	return err
}

var framePool sync.Pool

func frameBuf(n int) *[]byte {
	if bp, ok := framePool.Get().(*[]byte); ok && cap(*bp) >= n {
		return bp
	}
	b := make([]byte, 0, max(n, 32<<10))
	return &b
}

func ReadFrame(r *bufio.Reader, m proto.Message) error {
	size, err := binary.ReadUvarint(r)
	if err != nil {
		return err
	}
	if size > MaxFrame {
		return fmt.Errorf("a frame of %d bytes is over %d", size, MaxFrame)
	}
	bp := frameBuf(int(size))
	defer framePool.Put(bp)
	b := (*bp)[:size]
	if _, err := io.ReadFull(r, b); err != nil {
		if errors.Is(err, io.EOF) {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	return proto.Unmarshal(b, m)
}
