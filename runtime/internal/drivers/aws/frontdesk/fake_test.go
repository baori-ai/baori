package frontdesk

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

// The operations the tests name.
const (
	opGet = "GetItem"
	opPut = "PutItem"
)

// fakeDynamo answers the DynamoDB calls the desk makes, evaluating its fixed condition expressions under one lock.
type fakeDynamo struct {
	mu     sync.Mutex
	rows   map[string]item
	ttl    string
	fail   map[string]int
	tables map[string]bool
	stuck  bool
	// creating is how many more reads see a new table as CREATING, during which its TTL cannot be set.
	creating int
}

type request struct {
	TableName                 string            `json:"TableName"`
	Item                      item              `json:"Item"`
	Key                       item              `json:"Key"`
	ConditionExpression       string            `json:"ConditionExpression"`
	ExpressionAttributeNames  map[string]string `json:"ExpressionAttributeNames"`
	ExpressionAttributeValues item              `json:"ExpressionAttributeValues"`
}

func newFake(t *testing.T) (*fakeDynamo, Client) {
	t.Helper()
	fake := &fakeDynamo{rows: map[string]item{}, fail: map[string]int{}, tables: map[string]bool{}}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, Client{Call: &call.Client{
		Settings: aws.Settings{Region: "us-east-1", Endpoint: server.URL},
		Host:     Service, Service: Service, Retry: call.Retry{Attempts: 1},
	}}
}

func (f *fakeDynamo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	operation := strings.TrimPrefix(r.Header.Get("X-Amz-Target"), targetOf)
	var in request
	_ = json.NewDecoder(r.Body).Decode(&in)
	f.mu.Lock()
	defer f.mu.Unlock()
	if code, failing := f.fail[operation]; failing {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`{"__type":"AccessDeniedException"}`))
		return
	}
	out, code := f.answer(operation, in)
	w.Header().Set("X-Amzn-Errortype", code)
	if code != "" {
		w.WriteHeader(http.StatusBadRequest)
	}
	_ = json.NewEncoder(w).Encode(out)
}

func rowKey(key item) string { return key[attrScope]["S"] + "\x00" + key[attrName]["S"] }

func (f *fakeDynamo) answer(operation string, in request) (any, string) {
	switch operation {
	case "CreateTable":
		if f.tables[in.TableName] {
			return nil, inUse
		}
		f.tables[in.TableName] = true
		return nil, ""
	case "DescribeTable":
		status := "ACTIVE"
		if f.creating > 0 {
			status, f.creating = statusCreating, f.creating-1
		}
		return map[string]any{"Table": map[string]string{"TableArn": "arn:table/" + in.TableName, "TableStatus": status}}, ""
	case "UpdateTimeToLive":
		if f.creating > 0 {
			return nil, notFound
		}
		if f.ttl != "" {
			return nil, "ValidationException"
		}
		f.ttl = AttrTTL
		return nil, ""
	case "DescribeTimeToLive":
		status := "DISABLED"
		if f.ttl != "" {
			status = "ENABLED"
		}
		return map[string]any{"TimeToLiveDescription": map[string]string{
			"TimeToLiveStatus": status,
			"AttributeName":    f.ttl,
		}}, ""
	}
	return f.items(operation, in)
}

func (f *fakeDynamo) items(operation string, in request) (any, string) {
	if f.stuck && operation != opGet {
		return nil, conditional
	}
	switch operation {
	case opGet:
		return map[string]any{"Item": f.rows[rowKey(in.Key)]}, ""
	case opPut:
		if !f.holds(in.ConditionExpression, in.ExpressionAttributeValues, f.rows[rowKey(in.Item)]) {
			return nil, conditional
		}
		f.rows[rowKey(in.Item)] = in.Item
		return nil, ""
	case "DeleteItem":
		if !f.holds(in.ConditionExpression, in.ExpressionAttributeValues, f.rows[rowKey(in.Key)]) {
			return nil, conditional
		}
		delete(f.rows, rowKey(in.Key))
		return nil, ""
	}
	held := f.rows[rowKey(in.Key)]
	if !f.holds(in.ConditionExpression, in.ExpressionAttributeValues, held) {
		return nil, conditional
	}
	held[attrCount] = num(number(held[attrCount]) + number(in.ExpressionAttributeValues[":by"]))
	return map[string]any{"Attributes": item{attrCount: held[attrCount]}}, ""
}

//nolint:gocyclo // one scenario, read top to bottom
func (f *fakeDynamo) holds(condition string, values item, held item) bool {
	now, ends := number(values[":now"]), number(held[attrEnds])
	_, hasValue := held[attrValue]
	switch condition {
	case "":
		return true
	case absentOrExpired:
		return held == nil || ends <= now
	case liveExpr:
		return held != nil && ends > now
	case matchValue:
		return held != nil && ends > now && ends == number(values[":was"]) && held[attrValue]["S"] == values[":value"]["S"]
	default:
		return held != nil && ends > now && ends == number(values[":was"]) && !hasValue
	}
}
