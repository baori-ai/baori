package dataapi

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// quietFor is how long after its last answer the cluster is taken to be awake. Aurora pauses after five quiet minutes
// at the earliest, so a cluster heard within four is not asked again.
const quietFor = 4 * time.Minute

// wakePoll is the pause between two looks at a waking cluster. It is short and steady, not the growing wait of a
// statement, so a caller is answered soon after the cluster is.
const wakePoll = time.Second

// Awake says whether the store can answer now. A store heard from lately is awake and costs no call. Otherwise it sends
// one trivial read, which also starts the resume, and looks again until the cluster answers or within is used up, when
// it gives ErrResuming. Any other failure is left to the statement that meets it, which says it better.
func (s *Store) Awake(ctx context.Context, within time.Duration) error {
	return s.wire.awake(ctx, within)
}

// Awake is Store.Awake for the statements of this connector.
func (c *Connector) Awake(ctx context.Context, within time.Duration) error {
	return c.transport.awake(ctx, within)
}

func (t *transport) awake(ctx context.Context, within time.Duration) error {
	now := t.cfg.Clock.Now()
	if heard := t.heard.Load(); heard != 0 && now.Sub(time.Unix(0, heard)) < quietFor {
		return nil
	}
	deadline := now.Add(within)
	body, _ := json.Marshal(executeRequest{
		ResourceArn: t.cfg.ResourceARN, SecretArn: t.cfg.SecretARN, Database: t.cfg.Database, SQL: "SELECT 1",
		IncludeResultMetadata: true,
	})
	for {
		if !t.asleep(ctx, body) {
			return nil
		}
		if t.cfg.Clock.Now().Add(wakePoll).After(deadline) {
			return fmt.Errorf("%w: %s", ErrResuming, t.cfg.Database)
		}
		if err := t.cfg.Clock.Sleep(ctx, wakePoll); err != nil {
			return err
		}
	}
}

// asleep sends one trivial read and says whether the cluster answered that it is resuming.
func (t *transport) asleep(ctx context.Context, body []byte) bool {
	answer, err := t.post(ctx, pathExecute, body)
	return err == nil && resuming(answer)
}
