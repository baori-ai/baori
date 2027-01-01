package sandbox

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/stream/wsclient"
)

// Dial opens one connection to the WebSocket API a probe measures.
type Dial func(ctx context.Context) (*wsclient.Conn, error)

// Closed is how a watched connection ended: how long after it opened, and the close code, or Open when it was still
// open at the ceiling, so After is a lower bound.
type Closed struct {
	After time.Duration
	Code  int
	Open  bool
}

func (c Closed) String() string {
	if c.Open {
		return fmt.Sprintf("still open at %v", c.After)
	}
	return fmt.Sprintf("closed after %v with code %d", c.After, c.Code)
}

// Keepalive is the message Lifetime sends; on the environment's API it reaches the $default route.
const Keepalive = `{"action":"keepalive"}`

// IdleTime opens a connection, sends nothing and reports when the server closed it, or that it was open at ceiling.
func IdleTime(ctx context.Context, dial Dial, ceiling time.Duration) (Closed, error) {
	conn, err := dial(ctx)
	if err != nil {
		return Closed{}, fmt.Errorf("A4 idle: %w", err)
	}
	defer func() { _ = conn.Close() }()
	return watch(conn, time.Now(), ceiling)
}

// Lifetime opens a connection, sends Keepalive every keepalive so the server never sees it idle, and reports when
// the server closed it, or that it was open at ceiling.
func Lifetime(ctx context.Context, dial Dial, keepalive, ceiling time.Duration) (Closed, error) {
	conn, err := dial(ctx)
	if err != nil {
		return Closed{}, fmt.Errorf("A4 lifetime: %w", err)
	}
	defer func() { _ = conn.Close() }()
	opened := time.Now()
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(keepalive)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if conn.WriteText([]byte(Keepalive)) != nil {
					return
				}
			}
		}
	}()
	return watch(conn, opened, ceiling)
}

// watch reads until the server closes the connection or the ceiling passes; data frames are read and dropped.
func watch(conn *wsclient.Conn, opened time.Time, ceiling time.Duration) (Closed, error) {
	if err := conn.SetReadDeadline(opened.Add(ceiling)); err != nil {
		return Closed{}, err
	}
	for {
		if _, err := conn.Read(); err != nil {
			if code, open := ended(err); !open {
				return Closed{After: time.Since(opened), Code: code}, nil
			}
			return Closed{After: ceiling, Open: true}, nil
		}
	}
}

// ended reads a failed read: the close code, or open when the read only timed out. A connection gone some other
// way counts as an abnormal close.
func ended(err error) (int, bool) {
	var closed *wsclient.CloseError
	var timeout net.Error
	switch {
	case errors.As(err, &closed):
		return closed.Code, false
	case errors.As(err, &timeout) && timeout.Timeout():
		return 0, true
	default:
		return wsclient.CodeAbnormal, false
	}
}

// Frames is what LargestFrame found: the largest single text frame the server kept the connection open after, the
// smallest it refused and the close code it refused with; Refused is 0 when it accepted every size up to the high.
type Frames struct {
	Accepted, Refused, Code int
}

func (f Frames) String() string {
	if f.Refused == 0 {
		return fmt.Sprintf("every frame up to %d bytes accepted", f.Accepted)
	}
	return fmt.Sprintf("%d bytes accepted, %d bytes refused with code %d", f.Accepted, f.Refused, f.Code)
}

// probeHead and probeTail wrap a probe frame's padding, so the frame is a message the $default route takes.
const (
	probeHead = `{"action":"probe","pad":"`
	probeTail = `"}`
)

// LargestFrame searches, on a fresh connection per probe, for the largest single text frame between low and high
// bytes after which the server keeps the connection open, to within step. After each frame it sends a ping and waits
// up to settle: a pong or no answer means the frame was kept, a close or a reset means it was refused.
func LargestFrame(ctx context.Context, dial Dial, low, high, step int, settle time.Duration) (Frames, error) {
	if low < len(probeHead)+len(probeTail) || high <= low || step <= 0 {
		return Frames{}, fmt.Errorf("A4 frames: low %d, high %d and step %d do not make a search", low, high, step)
	}
	kept, code, err := accepts(ctx, dial, low, settle)
	if err != nil {
		return Frames{}, err
	}
	if !kept {
		return Frames{}, fmt.Errorf("A4 frames: even a %d byte frame was refused with code %d", low, code)
	}
	kept, code, err = accepts(ctx, dial, high, settle)
	if err != nil || kept {
		return Frames{Accepted: high}, err
	}
	return narrow(ctx, dial, Frames{Accepted: low, Refused: high, Code: code}, step, settle)
}

// narrow halves the gap between the accepted and the refused size until it is no wider than step.
func narrow(ctx context.Context, dial Dial, found Frames, step int, settle time.Duration) (Frames, error) {
	for found.Refused-found.Accepted > step {
		middle := found.Accepted + (found.Refused-found.Accepted)/2
		kept, code, err := accepts(ctx, dial, middle, settle)
		if err != nil {
			return Frames{}, err
		}
		if kept {
			found.Accepted = middle
		} else {
			found.Refused, found.Code = middle, code
		}
	}
	return found, nil
}

// accepts sends one text frame of size bytes on a fresh connection and says whether the server kept the connection.
func accepts(ctx context.Context, dial Dial, size int, settle time.Duration) (bool, int, error) {
	conn, err := dial(ctx)
	if err != nil {
		return false, 0, fmt.Errorf("A4 frames: dialling for a %d byte probe: %w", size, err)
	}
	defer func() { _ = conn.Close() }()
	frame := probeHead + strings.Repeat("x", size-len(probeHead)-len(probeTail)) + probeTail
	if conn.WriteText([]byte(frame)) != nil || conn.Ping([]byte("probe")) != nil {
		return false, wsclient.CodeAbnormal, nil
	}
	closed, err := watchPong(conn, settle)
	return closed == 0, closed, err
}

// watchPong waits up to settle for the pong: it answers 0 on the pong or on silence, or the close code.
func watchPong(conn *wsclient.Conn, settle time.Duration) (int, error) {
	if err := conn.SetReadDeadline(time.Now().Add(settle)); err != nil {
		return 0, err
	}
	for {
		frame, err := conn.Read()
		if err != nil {
			code, _ := ended(err)
			return code, nil
		}
		if frame.Op == wsclient.OpPong {
			return 0, nil
		}
	}
}

// Percentile is the sample at or under which p percent of the samples lie, by nearest rank, so it is always a time that
// was measured. No sample gives zero.
func Percentile(samples []time.Duration, p float64) time.Duration {
	if len(samples) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(samples))
	rank := int(math.Ceil(p / 100 * float64(len(sorted))))
	return sorted[min(max(rank, 1), len(sorted))-1]
}

// Spread is how samples are written in a log: how many there are, the middle one, the p95 and the largest.
func Spread(samples []time.Duration) string {
	return fmt.Sprintf("%d samples, p50 %v, p95 %v, largest %v", len(samples), Percentile(samples, 50),
		Percentile(samples, 95), Percentile(samples, 100))
}

// Lateness gives how long after each time a schedule was due its first start came. The schedule is due at first and
// then every period. A later start before the next due time is a delivery tried again, so it is left out, and a due
// time with no start gives no sample.
func Lateness(first time.Time, every time.Duration, starts []time.Time) []time.Duration {
	late, last := []time.Duration{}, -1
	for _, start := range slices.SortedFunc(slices.Values(starts), time.Time.Compare) {
		if start.Before(first) {
			continue
		}
		due := int(start.Sub(first) / every)
		if due == last {
			continue
		}
		late, last = append(late, start.Sub(first.Add(time.Duration(due)*every))), due
	}
	return late
}

// Largest finds the largest size a service takes, to within step: taken says whether it took one. It gives the largest
// size taken and the smallest refused, which is zero when every size up to high was taken.
func Largest(low, high, step int, taken func(size int) (bool, error)) (accepted, refused int, err error) {
	for _, size := range []int{low, high} {
		took, err := taken(size)
		if err != nil {
			return accepted, refused, err
		}
		if !took {
			refused = size
			break
		}
		accepted = size
	}
	for accepted > 0 && refused > 0 && refused-accepted > step {
		middle := accepted + (refused-accepted)/2
		took, err := taken(middle)
		if err != nil {
			return accepted, refused, err
		}
		if took {
			accepted = middle
		} else {
			refused = middle
		}
	}
	return accepted, refused, nil
}
