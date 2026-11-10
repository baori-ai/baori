package models

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
)

// mostFrame is the longest single server-sent event line a stream may carry.
const mostFrame = 1 << 20

// ErrStreamBroken is a stream that ended before its provider said it was done.
var ErrStreamBroken = errors.New("the stream broke off before its end")

// Frame is one server-sent event: its event name, when it has one, and its data lines joined.
type Frame struct {
	Event string
	Data  []byte
}

// ReadFrames reads a server-sent event stream with the standard library alone and hands each frame to each, which
// says whether the stream is done. A stream that ends or fails before each says so gives ErrStreamBroken.
func ReadFrames(from io.Reader, each func(Frame) (bool, error)) error {
	scanner := bufio.NewScanner(from)
	scanner.Buffer(make([]byte, 0, 64*1024), mostFrame)
	var frame Frame
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) > 0 {
			frame.add(line)
			continue
		}
		if frame.Event == "" && frame.Data == nil {
			continue
		}
		done, err := each(frame)
		if done || err != nil {
			return err
		}
		frame = Frame{}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("%w: %w", ErrStreamBroken, err)
	}
	return ErrStreamBroken
}

// add reads one line of a frame: its event name or a line of its data. Comments and other fields are let go.
func (f *Frame) add(line []byte) {
	field, value, _ := bytes.Cut(line, []byte(":"))
	value = bytes.TrimPrefix(value, []byte(" "))
	switch string(field) {
	case "event":
		f.Event = string(value)
	case "data":
		if f.Data != nil {
			f.Data = append(f.Data, '\n')
		}
		f.Data = append(append([]byte{}, f.Data...), value...)
	}
}
