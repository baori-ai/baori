package subjects

import (
	"context"
	"log/slog"
	"time"
)

const (
	actionShow    = "show"
	actionErase   = "erase"
	actionCorrect = "correct"
)

// Audited is the audit record of one show, erase or correct the guard ran: which, who asked, when, the subject by its
// kind and digest, and whether it was done. It never carries the subject id or a personal field, so the record itself
// keeps nothing a later erase would have to reach. A correction keeps neither the old text nor the new.
type Audited struct {
	Action        string
	Who           string
	At            time.Time
	SubjectKind   string
	SubjectDigest string
	Done          bool
}

// AuditMessage is the message of every audit record of a show, erase or correct in the guard's log.
const AuditMessage = "audit: subject"

func (s *Service) audit(ctx context.Context, record Audited, asked Asked) {
	record.At = s.now()
	record.SubjectKind = asked.Kind
	if subject, err := s.subject(asked); err == nil {
		record.SubjectDigest = subject.SubjectDigest
	}
	logger := s.Audit
	if logger == nil {
		logger = slog.Default()
	}
	logger.LogAttrs(ctx, slog.LevelInfo, AuditMessage, slog.String("action", record.Action),
		slog.String("who", record.Who), slog.Time("at", record.At), slog.String("subjectKind", record.SubjectKind),
		slog.String("subjectDigest", record.SubjectDigest), slog.Bool("done", record.Done))
}
