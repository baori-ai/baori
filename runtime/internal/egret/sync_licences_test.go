package egret

import (
	"context"
	"errors"
	"testing"
)

// licenceSink records what the connector hands it.
type licenceSink struct {
	calls [][]string
}

func (s *licenceSink) Take(licences []string) { s.calls = append(s.calls, licences) }

const bareReply = `{"contract_version":"1"}`

const relayed = `{"payloadType":"application/vnd.baori.licence.v1+json","payload":"e30=","signatures":[]}`

// @obligation AC-43
// TestAC43ADeliveredSyncHandsItsLicencesToTheSinkOnce hands the relayed licences over exactly as they came, once, and
// a reply with none gives the sink nothing.
func TestAC43ADeliveredSyncHandsItsLicencesToTheSinkOnce(t *testing.T) {
	rt := &recordingTransport{replies: []string{
		`{"contract_version":"1","licences":[` + relayed + `]}`,
		bareReply,
	}}
	conn := recordingConnector(t, rt)
	sink := &licenceSink{}
	conn.SetLicences(sink)
	for range rt.replies {
		if _, _, err := conn.Sync(context.Background(), okReport()); err != nil {
			t.Fatalf("the sync failed: %v", err)
		}
	}
	if len(sink.calls) != 1 || len(sink.calls[0]) != 1 || sink.calls[0][0] != relayed {
		t.Fatalf("the sink was given %v, want the one licence once", sink.calls)
	}
}

// @obligation AC-43
// TestAC43ALicenceOnANotDeliveredSyncIsNeverTaken leaves a licence on a server error alone, and a sync with no sink
// still works.
func TestAC43ALicenceOnANotDeliveredSyncIsNeverTaken(t *testing.T) {
	reply := `{"contract_version":"1","licences":[` + relayed + `]}`
	failed := recordingConnector(t, &recordingTransport{replies: []string{reply}, statuses: []int{500}})
	sink := &licenceSink{}
	failed.SetLicences(sink)
	if _, _, err := failed.Sync(context.Background(), okReport()); !errors.Is(err, ErrBackoff) {
		t.Fatalf("got %v, want a backoff", err)
	}
	if len(sink.calls) != 0 {
		t.Fatalf("the sink was given %v on a failed sync", sink.calls)
	}
	plain := recordingConnector(t, &recordingTransport{replies: []string{reply}})
	if _, _, err := plain.Sync(context.Background(), okReport()); err != nil {
		t.Fatalf("a sync with no sink failed: %v", err)
	}
}

// @obligation AC-43
// TestAC43DesiredAndConfigOnTheSyncReplyStayRefused refuses a reply carrying desired state or a config version, even
// beside licences, whole and with no licence read.
func TestAC43DesiredAndConfigOnTheSyncReplyStayRefused(t *testing.T) {
	for _, field := range []string{"desired", "config"} {
		var reply Reply
		err := reply.UnmarshalJSON([]byte(`{"contract_version":"1","licences":[` + relayed + `],"` + field + `":{}}`))
		if !errors.Is(err, ErrFieldRefused) || len(reply.Licences) != 0 {
			t.Errorf("%s: got %v with %d licences, want c9-field-refused", field, err, len(reply.Licences))
		}
	}
}
