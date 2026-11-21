package frontdesk

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	desk "github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

// raceRounds bounds how many times an increment that lost a race to create its item tries again.
const raceRounds = 16

// Desk is the front desk on one DynamoDB table, reading the time from now.
type Desk struct {
	Client Client
	Table  string
	Now    func() time.Time
}

var _ desk.Desk = (*Desk)(nil)

// namesFor is the attribute names the expressions use, and no other, since DynamoDB refuses an unused one.
func namesFor(expressions ...string) map[string]string {
	joined := strings.Join(expressions, " ")
	used := map[string]string{}
	for placeholder, name := range names() {
		if strings.Contains(joined, placeholder) {
			used[placeholder] = name
		}
	}
	return used
}

func keyOf(key desk.Key) item {
	return item{attrScope: str(key.Scope()), attrName: str(key.Name)}
}

func (d *Desk) unreachable(err error) error {
	return fmt.Errorf("%w: %w", desk.ErrUnreachable, err)
}

func (d *Desk) write(ctx context.Context, row item, condition string, values item) (bool, error) {
	in := map[string]any{fieldTable: d.Table, "Item": row}
	if condition != "" {
		in["ConditionExpression"] = condition
		in["ExpressionAttributeNames"] = namesFor(condition)
		in["ExpressionAttributeValues"] = values
	}
	err := d.Client.do(ctx, "PutItem", in, nil)
	if Is(err, conditional) {
		return false, nil
	}
	if err != nil {
		return false, d.unreachable(err)
	}
	return true, nil
}

func row(key desk.Key, value json.RawMessage, count int64, ends time.Time) item {
	held := keyOf(key)
	if len(value) > 0 {
		held[attrValue] = str(string(value))
	}
	held[attrCount] = num(count)
	held[attrEnds] = num(nanos(ends))
	held[AttrTTL] = num(ttlOf(ends))
	return held
}

// Put keeps an item, or for an only-if-absent put keeps it only when no live item holds the key.
func (d *Desk) Put(ctx context.Context, put desk.Put) (desk.Outcome, error) {
	if err := desk.CheckPut(put); err != nil {
		return "", err
	}
	condition, values := "", item(nil)
	if put.OnlyIfAbsent {
		condition, values = absentOrExpired, item{placeNow: num(nanos(d.Now()))}
	}
	written, err := d.write(ctx, row(put.Item.Key, put.Item.Value, 0, put.Item.ExpiresAt), condition, values)
	if err != nil {
		return "", err
	}
	if !written {
		return desk.Exists, nil
	}
	return desk.Written, nil
}

// Get reads a live item with a strongly consistent read; an expired one is nothing.
func (d *Desk) Get(ctx context.Context, key desk.Key) (desk.Item, bool, error) {
	if err := desk.Check(key); err != nil {
		return desk.Item{}, false, err
	}
	var got struct {
		Item item `json:"Item"`
	}
	err := d.Client.do(ctx, "GetItem", map[string]any{fieldTable: d.Table, fieldKey: keyOf(key), "ConsistentRead": true},
		&got)
	if err != nil {
		return desk.Item{}, false, d.unreachable(err)
	}
	if got.Item == nil {
		return desk.Item{}, false, nil
	}
	ends := time.Unix(0, number(got.Item[attrEnds])).UTC()
	if !desk.Live(ends, d.Now()) {
		return desk.Item{}, false, nil
	}
	held := desk.Item{Key: key, Count: number(got.Item[attrCount]), ExpiresAt: ends}
	if value, found := got.Item[attrValue]; found {
		held.Value = json.RawMessage(value["S"])
	}
	return held, true, nil
}

// Delete removes an item, whether or not it is there.
func (d *Desk) Delete(ctx context.Context, key desk.Key) error {
	if err := desk.Check(key); err != nil {
		return err
	}
	if err := d.Client.do(ctx, "DeleteItem", map[string]any{fieldTable: d.Table, fieldKey: keyOf(key)}, nil); err != nil {
		return d.unreachable(err)
	}
	return nil
}

// Swap replaces or deletes the live item under the key only while it holds exactly was, in one conditional write.
func (d *Desk) Swap(ctx context.Context, key desk.Key, was desk.Match, next *desk.Item) (bool, error) {
	if err := desk.CheckSwap(key, next); err != nil {
		return false, err
	}
	condition, values := matchNoValue, item{placeNow: num(nanos(d.Now())), ":was": num(nanos(was.ExpiresAt))}
	if len(was.Value) > 0 {
		condition, values[":value"] = matchValue, str(string(was.Value))
	}
	if next != nil {
		return d.write(ctx, row(key, next.Value, 0, next.ExpiresAt), condition, values)
	}
	err := d.Client.do(ctx, "DeleteItem", map[string]any{
		fieldTable: d.Table, fieldKey: keyOf(key), "ConditionExpression": condition,
		"ExpressionAttributeNames": namesFor(condition), "ExpressionAttributeValues": values,
	}, nil)
	if Is(err, conditional) {
		return false, nil
	}
	if err != nil {
		return false, d.unreachable(err)
	}
	return true, nil
}

// Increment adds by to the count of a live item, keeping its expiry, or starts a missing or expired item at by. A
// caller that loses the race to start it adds to the winner's item instead.
func (d *Desk) Increment(ctx context.Context, key desk.Key, by int64, expiresAt time.Time) (int64, error) {
	if err := desk.CheckIncrement(key, expiresAt); err != nil {
		return 0, err
	}
	for range raceRounds {
		now := item{placeNow: num(nanos(d.Now()))}
		var updated struct {
			Attributes item `json:"Attributes"`
		}
		err := d.Client.do(ctx, "UpdateItem", map[string]any{
			fieldTable: d.Table, fieldKey: keyOf(key), "UpdateExpression": addCount, "ConditionExpression": liveExpr,
			"ExpressionAttributeNames":  namesFor(addCount, liveExpr),
			"ExpressionAttributeValues": item{placeNow: now[placeNow], ":by": num(by)}, "ReturnValues": "UPDATED_NEW",
		}, &updated)
		if err == nil {
			return number(updated.Attributes[attrCount]), nil
		}
		if !Is(err, conditional) {
			return 0, d.unreachable(err)
		}
		started, err := d.write(ctx, row(key, nil, by, expiresAt), absentOrExpired, now)
		if err != nil {
			return 0, err
		}
		if started {
			return by, nil
		}
	}
	return 0, fmt.Errorf("%w: the count of %s kept changing under %d tries", desk.ErrUnreachable, key.Name, raceRounds)
}

// Is says whether err is a DynamoDB refusal with the code.
func Is(err error, code string) bool {
	return call.Is(err, code)
}
