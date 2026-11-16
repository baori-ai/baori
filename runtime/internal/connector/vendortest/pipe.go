package vendortest

import (
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// stream is one direction of an in-memory connection. A write never waits, as on a socket with room in its buffer,
// so two ends that close at once each send their goodbye and neither hangs.
type stream struct {
	mu     sync.Mutex
	data   []byte
	ready  chan struct{}
	closed chan struct{}
	once   sync.Once
	empty  func()
}

func newStream() *stream {
	return &stream{ready: make(chan struct{}, 1), closed: make(chan struct{})}
}

func (s *stream) put(p []byte) (int, error) {
	s.mu.Lock()
	select {
	case <-s.closed:
		s.mu.Unlock()
		return 0, net.ErrClosed
	default:
	}
	s.data = append(s.data, p...)
	s.mu.Unlock()
	select {
	case s.ready <- struct{}{}:
	default:
	}
	return len(p), nil
}

// errChanged says a read deadline moved while a read waited, so the read starts again under the new one.
var errChanged = errors.New("the read deadline changed")

func (s *stream) take(p []byte, expired, changed <-chan struct{}) (int, error) {
	for {
		s.mu.Lock()
		if len(s.data) > 0 {
			n := copy(p, s.data)
			s.data = s.data[n:]
			s.mu.Unlock()
			return n, nil
		}
		select {
		case <-s.closed:
			s.mu.Unlock()
			return 0, io.EOF
		default:
		}
		s.mu.Unlock()
		if s.empty != nil {
			s.empty()
		}
		select {
		case <-s.ready:
		case <-s.closed:
		case <-expired:
			return 0, os.ErrDeadlineExceeded
		case <-changed:
			return 0, errChanged
		}
	}
}

func (s *stream) close() {
	s.once.Do(func() { close(s.closed) })
}

// end is one side of an in-memory connection, with read deadlines on the bubble's clock.
type end struct {
	in, out *stream
	open    *atomic.Int64
	closing sync.Once

	mu      sync.Mutex
	expired chan struct{}
	changed chan struct{}
	timer   *time.Timer
}

func connected(open *atomic.Int64) (client, server *end) {
	up, down := newStream(), newStream()
	client = &end{in: down, out: up, open: open, changed: make(chan struct{})}
	server = &end{in: up, out: down, changed: make(chan struct{})}
	return client, server
}

func (e *end) Read(p []byte) (int, error) {
	for {
		e.mu.Lock()
		expired, changed := e.expired, e.changed
		e.mu.Unlock()
		if n, err := e.in.take(p, expired, changed); !errors.Is(err, errChanged) {
			return n, err
		}
	}
}

func (e *end) Write(p []byte) (int, error) {
	return e.out.put(p)
}

func (e *end) Close() error {
	e.closing.Do(func() {
		if e.open != nil {
			e.open.Add(-1)
		}
		e.in.close()
		e.out.close()
	})
	return nil
}

func (e *end) LocalAddr() net.Addr {
	return address()
}

func (e *end) RemoteAddr() net.Addr {
	return address()
}

func (e *end) SetDeadline(t time.Time) error {
	return e.SetReadDeadline(t)
}

func (e *end) SetWriteDeadline(time.Time) error {
	return nil
}

func (e *end) SetReadDeadline(t time.Time) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.timer != nil {
		e.timer.Stop()
	}
	close(e.changed)
	e.changed = make(chan struct{})
	e.expired = nil
	if t.IsZero() {
		return nil
	}
	expired := make(chan struct{})
	e.expired = expired
	if !t.After(time.Now()) {
		close(expired)
		return nil
	}
	e.timer = time.AfterFunc(time.Until(t), func() { close(expired) })
	return nil
}
