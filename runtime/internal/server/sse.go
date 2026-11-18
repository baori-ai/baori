package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
)

// frameTimeout bounds how long one batch of frames may take to reach a client.
const frameTimeout = 30 * time.Second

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
	wake, cancel := s.options.Hub.Subscribe(id)
	defer cancel()
	batch, err := s.options.Store.Events(id, from)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	caught, place := s.options.Hub.Live().CatchUp(id)
	stream := eventStream{
		w: w, controller: http.NewResponseController(w), next: from, batch: batch, wake: wake, live: caught, place: place,
	}
	if err := s.follow(r, &stream); err != nil {
		s.options.Logger.Warn("an event stream ended early", slog.String("runId", id), slog.Any("error", err))
	}
}

func (s *Server) follow(r *http.Request, stream *eventStream) error {
	for {
		ended, err := stream.send(stream.batch, stream.live)
		if ended || err != nil {
			return err
		}
		select {
		case <-stream.wake:
		case <-r.Context().Done():
			return nil
		}
		stream.batch, err = s.options.Store.Events(r.PathValue("id"), stream.next)
		if err != nil {
			return fmt.Errorf("reading events: %w", err)
		}
		stream.live, stream.place = s.options.Hub.Live().Since(r.PathValue("id"), stream.place)
	}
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
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encoding event %d: %w", event.Seq, err)
	}
	if _, err := fmt.Fprintf(e.w, "id: %d\ndata: %s\n\n", event.Seq, data); err != nil {
		return fmt.Errorf("writing event %d: %w", event.Seq, err)
	}
	return nil
}

func (e *eventStream) writeLive(event events.Event) error {
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encoding streamed text: %w", err)
	}
	if _, err := fmt.Fprintf(e.w, "data: %s\n\n", data); err != nil {
		return fmt.Errorf("writing streamed text: %w", err)
	}
	return nil
}
