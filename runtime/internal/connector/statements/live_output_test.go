package statements

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector"
)

func declaredRows(status string) json.RawMessage {
	return json.RawMessage(`{"type":"object","additionalProperties":false,"required":["rows","rowCount"],` +
		`"properties":{"rowCount":{"type":"integer","minimum":0},"rows":{"type":"array","maxItems":2,"items":{` +
		`"type":"object","additionalProperties":false,"properties":{"id":{"type":"integer"},` +
		`"status":{"type":"` + status + `"}}}}}}`)
}

func TestAC44AStatementAnswerIsCheckedAgainstItsDeclaredOutputAndOneOffItIsRefusedAsUnknown(t *testing.T) {
	executor := rig(openRows(), rigURL)
	live := &connector.Live{Statements: executor}
	tool := findTool()
	tool.Output = declaredRows("string")
	answer, err := live.Call(context.Background(), tool, map[string]any{colStatus: valueOpen})
	if err != nil || answer.(map[string]any)["rowCount"] != 2 {
		t.Fatalf("a result in its declared output passes, got %v and %v", answer, err)
	}
	tool.Output = declaredRows("integer")
	answer, err = live.Call(context.Background(), tool, map[string]any{colStatus: valueOpen})
	var failure *connector.Failure
	if !errors.Is(err, connector.ErrAnswer) || errors.As(err, &failure) || answer != nil {
		t.Fatalf("a result off its declared output is refused with an unknown outcome, got %v and %v", answer, err)
	}
}

func TestAC67ALiveMySQLAnswerOfEveryMappedTypePassesTheOutputTheBuildDeclares(t *testing.T) {
	cases := mappedColumns()
	columns, names, row := map[string]string{}, []string{}, []driver.Value{}
	properties := []string{}
	schemas := map[string]string{
		kindDecimal:  `{"type":["string","null"],"pattern":"^-?[0-9]+(\\.[0-9]+)?$"}`,
		kindDatetime: `{"type":["string","null"],"format":"date-time"}`,
		kindDate:     `{"type":["string","null"],"format":"date"}`,
		kindBit:      `{"type":["integer","null"],"minimum":0}`, kindBoolean: `{"type":["boolean","null"]}`,
		kindBinary:  `{"type":["string","null"],"pattern":"^[A-Za-z0-9+/]*={0,2}$"}`,
		kindInteger: `{"type":["integer","null"]}`,
		typeBigint:  `{"type":["integer","null"]}`, "double": `{"type":["number","null"]}`,
		typeText: `{"type":["string","null"]}`, kindJSON: `{}`,
	}
	for _, one := range cases {
		columns[one.name] = one.kind
		names, row = append(names, one.name), append(row, one.held)
		properties = append(properties, `"`+one.name+`":`+schemas[one.kind])
	}
	tool := myTool("read", 5000, columns)
	tool.Output = json.RawMessage(`{"type":"object","additionalProperties":false,"required":["rows","rowCount"],` +
		`"properties":{"rowCount":{"type":"integer","minimum":0},"rows":{"type":"array","maxItems":5,"items":{` +
		`"type":"object","additionalProperties":false,"properties":{` + strings.Join(properties, ",") + `}}}}}`)
	live := &connector.Live{MySQL: myRig(&server{columns: names, rows: [][]driver.Value{row}}, myDSN)}
	if _, err := live.Call(context.Background(), tool, map[string]any{colStatus: valueOpen}); err != nil {
		t.Fatalf("each mapped column passes the declared output, got %v", err)
	}
}
