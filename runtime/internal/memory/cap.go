package memory

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// DefaultMaxKb is the size cap of one record when the memory names none.
const DefaultMaxKb = 2

// ErrTooLarge marks a write the size cap refused. The stored record is left as it was.
var ErrTooLarge = errors.New("the write would pass the memory's size cap")

// Remember merges one write and holds the result to the size cap (rule 3). The cap counts the whole record as the
// guard stores it, fields and envelope with its kept operation ids, before personal fields are sealed. A write that
// would pass it is refused, never cut short, and the stored record comes back unchanged.
func Remember(stored wire.Body, found bool, write Write, shape Shape, by Writer) (wire.Body, bool, error) {
	merged, applied := Merge(stored, found, write, shape, by)
	if !applied {
		return stored, false, nil
	}
	if err := capped(merged, shape.MaxKb); err != nil {
		return stored, false, err
	}
	return merged, true, nil
}

// Size is how many bytes the cap counts for a record.
func Size(body wire.Body) int {
	data, err := json.Marshal(body)
	if err != nil {
		return 0
	}
	return len(data)
}

func capped(body wire.Body, maxKb int) error {
	if maxKb <= 0 {
		maxKb = DefaultMaxKb
	}
	limit := maxKb * 1024
	if size := Size(body); size > limit {
		return fmt.Errorf("%w: the record would be %d bytes and its cap is %d KB (%d bytes), so nothing was written; "+
			"remember fewer or shorter fields, or raise maxKb on the memory class", ErrTooLarge, size, maxKb, limit)
	}
	return nil
}
