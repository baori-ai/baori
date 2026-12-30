package rds

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// AwakeCapacity is the least capacity of a run database that never pauses, in capacity units.
const AwakeCapacity = "0.5"

// ErrMode refuses a way to rest that is neither pause nor stay_awake.
var ErrMode = errors.New("the run database rests by pause or stay_awake alone")

// Rest sets how the cluster rests, from now on: drivers.SleepPause lets it pause at 0 units after
// SecondsUntilAutoPause idle, drivers.SleepStayAwake keeps AwakeCapacity on. The largest capacity is not sent, so the
// one the cluster has stays.
// https://docs.aws.amazon.com/AmazonRDS/latest/APIReference/API_ModifyDBCluster.html
func (c Client) Rest(ctx context.Context, id, mode string) error {
	values := url.Values{fieldAction: {"ModifyDBCluster"}, fieldCluster: {id}, "ApplyImmediately": {on}}
	switch mode {
	case drivers.SleepPause:
		values.Set(fieldLeast, MinCapacity)
		values.Set(fieldIdle, SecondsUntilAutoPause)
	case drivers.SleepStayAwake:
		values.Set(fieldLeast, AwakeCapacity)
	default:
		return fmt.Errorf("%w, found %q", ErrMode, mode)
	}
	return c.query(ctx, values, nil)
}
