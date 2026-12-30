package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/pages"
	"github.com/baori-ai/baori/runtime/internal/stream/relay"
)

// frameTimeout bounds how long one batch of frames may take to reach a client.
const frameTimeout = 30 * time.Second

// HeartbeatEvery is how often an idle event stream is sent a heartbeat comment, below the 10 minute idle limit of
// the proxies and load balancers in front of it. A heartbeat carries no seq, so Last-Event-ID never moves for one.
const HeartbeatEvery = 5 * time.Minute

// Broadcasting hands every run's events to Options.Broadcast, beside the built-in SSE, until the context ends. With
// no broadcaster it returns at once.
func (s *Server) Broadcasting(ctx context.Context) error {
	if s.options.Broadcast == nil || s.options.Hub == nil {
		return nil
	}
	return relay.New(relay.Options{
		Hub: s.options.Hub, Events: s.options.Store, Broadcast: s.options.Broadcast, Clock: s.clock(),
		Logger: s.options.Logger,
	}).Run(ctx)
}

func (s *Server) clock() relay.Clock {
	if s.options.Clock != nil {
		return s.options.Clock
	}
	return scheduler.SystemClock{}
}

// heartbeats signals every HeartbeatEvery on the server's clock until the context ends. A clock that does not move
// while it sleeps, as a test's instant clock, gives none.
func (s *Server) heartbeats(ctx context.Context) <-chan struct{} {
	beat := make(chan struct{}, 1)
	clock := s.clock()
	go func() {
		last := clock.Now()
		for clock.Sleep(ctx, HeartbeatEvery) == nil {
			now := clock.Now()
			if now.Sub(last) < HeartbeatEvery {
				return
			}
			last = now
			select {
			case beat <- struct{}{}:
			default:
			}
		}
	}()
	return beat
}

var errBadFrom = errors.New("from must be a whole number of 0 or more")

// streamEvents registers with the hub before reading the store, so an event appended in between wakes the loop and no
// event can fall between replay and live. Each read starts after the last seq sent, so none is sent twice.
func (s *Server) streamEvents(w http.ResponseWriter, r *http.Request) {
	from, err := startingSeq(r)
	if err != nil {
		writeSentence(w, http.StatusBadRequest, err.Error())
		return
	}
	id := r.PathValue("id")
	if !s.guardRead(w, r, id) {
		return
	}
	if sentence := s.halted(); sentence != "" {
		writeSentence(w, http.StatusServiceUnavailable, sentence)
		return
	}
	wake, cancel := s.options.Hub.Subscribe(id)
	defer cancel()
	batch, err := pages.Read(s.options.Store, id, from)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	caught, place := s.options.Hub.Live().CatchUp(id)
	ctx, stop := context.WithCancel(r.Context())
	defer stop()
	stream := eventStream{
		w: w, controller: http.NewResponseController(w), next: from, batch: batch, wake: wake, live: caught, place: place,
		refs: s.options.Hub.Refs(), run: id, beat: s.heartbeats(ctx),
		halted: func() bool { return s.halted() != "" },
	}
	if err := s.follow(r, &stream); err != nil {
		s.options.Logger.Warn("an event stream ended early", slog.String("runId", id), slog.Any("error", err))
	}
}

// follow sends a page, then waits for a wake-up or a heartbeat; a full page is followed by the next at once, so a
// resume from seq 0 on a long run reads the history in pages and never at once.
func (s *Server) follow(r *http.Request, stream *eventStream) error {
	for {
		ended, err := stream.send(stream.batch, stream.live)
		if ended || err != nil {
			return err
		}
		if !pages.Full(stream.batch) {
			if quit, err := stream.idle(r.Context()); quit || err != nil {
				return err
			}
		}
		stream.batch, err = pages.Read(s.options.Store, r.PathValue("id"), stream.next)
		if err != nil {
			return fmt.Errorf("reading events: %w", err)
		}
		stream.live, stream.place = s.options.Hub.Live().Since(r.PathValue("id"), stream.place)
	}
}

// halted gives the sentence a door that would hold a copy answers during an emergency stop on a guard whose copies are
// capped, empty at any other time and on any other guard.
// A state that cannot be read halts nothing here: the reads that follow say so.
func (s *Server) halted() string {
	if s.options.Controls == nil || s.options.Controls.Capacity() == nil {
		return ""
	}
	verdict, err := s.options.Controls.Verdict(seams.ColumnNewRuns)
	if err != nil || verdict.Action != store.ControlEmergencyStop {
		return ""
	}
	return verdict.Sentence
}

func startingSeq(r *http.Request) (int, error) {
	if text := r.URL.Query().Get("from"); text != "" || r.URL.Query().Has("from") {
		return parseSeq(text)
	}
	if text := r.Header.Get("Last-Event-ID"); text != "" {
		last, err := parseSeq(text)
		return last + 1, err
	}
	return 0, nil
}

func parseSeq(text string) (int, error) {
	seq, err := strconv.Atoi(text)
	if err != nil || seq < 0 {
		return 0, errBadFrom
	}
	return seq, nil
}

type eventStream struct {
	w          http.ResponseWriter
	controller *http.ResponseController
	next       int
	batch      []events.Event
	wake       <-chan struct{}
	// live is the streamed text to send after the batch, and place the reader's place in the run's live text.
	live  []events.Event
	place int
	refs  stream.RefStore
	run   string
	beat  <-chan struct{}
	// halted says an emergency stop is in force, so an open stream ends at its next heartbeat.
	halted func() bool
}

// idle waits for the run's next wake-up, writing a heartbeat comment each time one is due; it says to quit when the
// reader went away or an emergency stop is in force.
func (e *eventStream) idle(ctx context.Context) (bool, error) {
	for {
		select {
		case <-e.wake:
			return false, nil
		case <-ctx.Done():
			return true, nil
		case <-e.beat:
			if e.halted() {
				return true, nil
			}
			if err := e.heartbeat(); err != nil {
				return true, err
			}
		}
	}
}

func (e *eventStream) heartbeat() error {
	_ = e.controller.SetWriteDeadline(time.Now().Add(frameTimeout))
	if _, err := fmt.Fprint(e.w, ": heartbeat\n\n"); err != nil {
		return fmt.Errorf("writing a heartbeat: %w", err)
	}
	return e.controller.Flush()
}

// encode gives an event as a frame's data, a body over stream.MaxInline replaced by its reference.
func (e *eventStream) encode(event events.Event) ([]byte, error) {
	data, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}
	return stream.Reduce(e.run, int64(event.Seq), data, e.refs)
}

// send writes a batch and then the streamed text, and flushes them; it says when the run's last event has gone out.
// Streamed text goes with no id, so a reader's Last-Event-ID stays the seq of the last stored event.
func (e *eventStream) send(batch, live []events.Event) (bool, error) {
	if err := e.controller.SetWriteDeadline(time.Now().Add(frameTimeout)); err != nil {
		return false, fmt.Errorf("setting the write deadline: %w", err)
	}
	ended := false
	for _, event := range batch {
		if err := e.writeFrame(event); err != nil {
			return false, err
		}
		e.next = event.Seq + 1
		ended = event.Type == events.TypeRunFinished || event.Type == events.TypeRunError
	}
	for _, event := range live {
		if err := e.writeLive(event); err != nil {
			return false, err
		}
	}
	if err := e.controller.Flush(); err != nil {
		return false, fmt.Errorf("flushing the stream: %w", err)
	}
	return ended, nil
}

func (e *eventStream) writeFrame(event events.Event) error {
	data, err := e.encode(event)
	if err != nil {
		return fmt.Errorf("encoding event %d: %w", event.Seq, err)
	}
	if _, err := fmt.Fprintf(e.w, "id: %d\ndata: %s\n\n", event.Seq, data); err != nil {
		return fmt.Errorf("writing event %d: %w", event.Seq, err)
	}
	return nil
}

func (e *eventStream) writeLive(event events.Event) error {
	data, err := e.encode(event)
	if err != nil {
		return fmt.Errorf("encoding streamed text: %w", err)
	}
	if _, err := fmt.Fprintf(e.w, "data: %s\n\n", data); err != nil {
		return fmt.Errorf("writing streamed text: %w", err)
	}
	return nil
}
