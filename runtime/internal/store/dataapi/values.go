package dataapi

import (
	"database/sql/driver"
	"fmt"
	"time"
)

// timeLayout is how a time rides to the Data API as text, the form Postgres reads a timestamp from.
const timeLayout = "2006-01-02 15:04:05.999999"

// field is one Data API typed value, in a parameter or a result cell. A vector column rides as its text in StringValue
// and is cast in the SQL the dialect emits, so the driver holds no special vector case.
type field struct {
	IsNull       *bool    `json:"isNull,omitempty"`
	BooleanValue *bool    `json:"booleanValue,omitempty"`
	LongValue    *int64   `json:"longValue,omitempty"`
	DoubleValue  *float64 `json:"doubleValue,omitempty"`
	StringValue  *string  `json:"stringValue,omitempty"`
	BlobValue    []byte   `json:"blobValue,omitempty"`
}

// toField maps a Go value the standard converter already produced to its Data API typed field. Sealed bytes ride as a
// blob, so the driver seals nothing and widens nothing.
func toField(v driver.Value) (field, error) {
	switch value := v.(type) {
	case nil:
		yes := true
		return field{IsNull: &yes}, nil
	case bool:
		return field{BooleanValue: &value}, nil
	case int64:
		return field{LongValue: &value}, nil
	case float64:
		return field{DoubleValue: &value}, nil
	case string:
		return field{StringValue: &value}, nil
	case []byte:
		return field{BlobValue: value}, nil
	case time.Time:
		text := value.UTC().Format(timeLayout)
		return field{StringValue: &text}, nil
	}
	return field{}, fmt.Errorf("a value of type %T cannot be sent to the Data API store", v)
}

// fromField maps a Data API typed result cell back to a Go value the standard scanner assigns.
func fromField(f field) driver.Value {
	switch {
	case f.IsNull != nil && *f.IsNull:
		return nil
	case f.BooleanValue != nil:
		return *f.BooleanValue
	case f.LongValue != nil:
		return *f.LongValue
	case f.DoubleValue != nil:
		return *f.DoubleValue
	case f.StringValue != nil:
		return *f.StringValue
	case f.BlobValue != nil:
		return f.BlobValue
	}
	return nil
}
