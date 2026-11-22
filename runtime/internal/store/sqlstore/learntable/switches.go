package learntable

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Switches keeps the Momo switches in learning_switches, by tenant and agent, the agent "*" meaning every agent. It is
// a learning.Switches.
type Switches struct {
	D Dialect
}

var _ learning.Switches = Switches{}

// Get gives the agent's own switch, else the switch of every agent, else off.
func (s Switches) Get(ctx context.Context, tenant, agent string) (learning.Switch, error) {
	rows, err := s.D.DB.QueryContext(ctx, s.D.Q(`SELECT agent, on_, by_, at FROM learning_switches
		WHERE tenant = ? AND agent IN (?, ?)`), tenant, agent, learning.EveryAgent)
	if err != nil {
		return learning.Switch{}, fmt.Errorf("reading the Momo switch of %s: %w", agent, err)
	}
	defer func() { _ = rows.Close() }()
	found := map[string]learning.Switch{}
	for rows.Next() {
		var held learning.Switch
		var on int
		var nanos int64
		if err := rows.Scan(&held.Agent, &on, &held.By, &nanos); err != nil {
			return learning.Switch{}, fmt.Errorf("reading a Momo switch: %w", err)
		}
		held.On, held.At = on == 1, time.Unix(0, nanos).UTC()
		found[held.Agent] = held
	}
	if err := rows.Err(); err != nil {
		return learning.Switch{}, fmt.Errorf("reading the Momo switch of %s: %w", agent, err)
	}
	if own, ok := found[agent]; ok {
		return own, nil
	}
	if every, ok := found[learning.EveryAgent]; ok {
		return every, nil
	}
	return learning.Switch{Agent: agent}, nil
}

// Set keeps a switch, replacing the switch of the same agent.
func (s Switches) Set(ctx context.Context, tenant string, sw learning.Switch) error {
	on := 0
	if sw.On {
		on = 1
	}
	err := s.D.Tx(ctx, true, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, s.D.Q(`INSERT INTO learning_switches (tenant, agent, on_, by_, at)
			VALUES (?, ?, ?, ?, ?) ON CONFLICT (tenant, agent) DO UPDATE SET on_ = excluded.on_,
			by_ = excluded.by_, at = excluded.at`), tenant, sw.Agent, on, sw.By, sw.At.UnixNano())
		return err
	})
	if err != nil {
		return fmt.Errorf("keeping the Momo switch of %s: %w", sw.Agent, err)
	}
	return nil
}
