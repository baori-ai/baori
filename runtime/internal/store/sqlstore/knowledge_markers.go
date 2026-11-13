package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// Marker gives the resume marker a connection source of a set was last synced to, empty before its first sync.
func (k *Knowledge) Marker(ctx context.Context, scope wire.Scope) (string, error) {
	var position string
	err := k.s.db.QueryRowContext(ctx, k.s.q(`SELECT position FROM knowledge_sync
		WHERE tenant = ? AND kset = ? AND source = ?`), scope.Tenant, scope.Set, scope.Source).Scan(&position)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return position, knowledgeErr(err)
}

// KeepMarker keeps the resume marker a sync was applied to, with when, for the next sync of the source.
func (k *Knowledge) KeepMarker(ctx context.Context, scope wire.Scope, marker string) error {
	_, err := k.s.db.ExecContext(ctx, k.s.q(`INSERT INTO knowledge_sync (tenant, kset, source, position, synced)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (tenant, kset, source)
		DO UPDATE SET position = excluded.position, synced = excluded.synced`),
		scope.Tenant, scope.Set, scope.Source, marker, time.Now().UnixMilli())
	return knowledgeErr(err)
}
