package channels

import "github.com/baori-ai/baori/runtime/internal/engine"

// sending is one note waiting to be shown, with where to report what its cards did.
type sending struct {
	note   engine.ChannelNote
	report func([]engine.CardSent)
}

// Send shows a note on its approval channels away from the caller, and reports what each card did once they are
// shown. The notes of one approval are shown in the order they were sent, so a card is posted before it is updated;
// a slow or failing channel never holds the caller. After Close a note is dropped.
func (s *Service) Send(note engine.ChannelNote, report func([]engine.CardSent)) {
	id := note.Approval.ID
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return
	}
	pending, busy := s.queued[id]
	s.queued[id] = append(pending, sending{note: note, report: report})
	if !busy {
		s.owner.Go(func() { s.drain(id) })
	}
}

func (s *Service) drain(id string) {
	for {
		next, more := s.take(id)
		if !more {
			return
		}
		sent := s.Tell(next.note)
		if s.ctx.Err() != nil {
			s.dropAll(id)
			return
		}
		next.report(sent)
	}
}

func (s *Service) take(id string) (sending, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending := s.queued[id]
	if len(pending) == 0 {
		delete(s.queued, id)
		return sending{}, false
	}
	s.queued[id] = pending[1:]
	return pending[0], true
}

func (s *Service) dropAll(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.queued, id)
}
