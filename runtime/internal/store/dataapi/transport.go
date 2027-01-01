package dataapi

import (
	"bytes"
	"context"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/baori-ai/baori/runtime/internal/sigv4"
)

// The Data API resource paths, one per action the driver speaks.
const (
	pathExecute  = "/Execute"
	pathBatch    = "/BatchExecute"
	pathBegin    = "/BeginTransaction"
	pathCommit   = "/CommitTransaction"
	pathRollback = "/RollbackTransaction"
)

const answerLimit = 1 << 24

// headerErrorType is the header real AWS names an error code in, such as
// DatabaseResumingException:http://internal.amazon.com/coral/com.amazon.rdsdataservice/.
const headerErrorType = "X-Amzn-Errortype"

// reply is one Data API answer: its status, the error type header and the body.
type reply struct {
	status    int
	errorType string
	body      []byte
}

// transport signs and sends one Data API request, and holds the configuration every request reads.
type transport struct {
	cfg Config
	// heard is when the cluster last answered a call, in Unix nanoseconds; zero before the first.
	heard atomic.Int64
}

type executeRequest struct {
	ResourceArn           string      `json:"resourceArn"`
	SecretArn             string      `json:"secretArn"`
	Database              string      `json:"database"`
	SQL                   string      `json:"sql"`
	Parameters            []parameter `json:"parameters,omitempty"`
	IncludeResultMetadata bool        `json:"includeResultMetadata"`
	TransactionID         string      `json:"transactionId,omitempty"`
}

type batchRequest struct {
	ResourceArn   string        `json:"resourceArn"`
	SecretArn     string        `json:"secretArn"`
	Database      string        `json:"database"`
	SQL           string        `json:"sql"`
	ParameterSets [][]parameter `json:"parameterSets,omitempty"`
}

type txRequest struct {
	ResourceArn   string `json:"resourceArn"`
	SecretArn     string `json:"secretArn"`
	Database      string `json:"database,omitempty"`
	TransactionID string `json:"transactionId,omitempty"`
}

// execute runs one statement and reads its answer.
func (t *transport) execute(ctx context.Context, txID, sql string, args []driver.NamedValue) (executeResult, error) {
	params, err := parameters(args)
	if err != nil {
		return executeResult{}, err
	}
	body, _ := json.Marshal(executeRequest{
		ResourceArn: t.cfg.ResourceARN, SecretArn: t.cfg.SecretARN, Database: t.cfg.Database, SQL: sql,
		Parameters: params, IncludeResultMetadata: true, TransactionID: txID,
	})
	var out executeResult
	return out, t.read(ctx, pathExecute, body, &out, isRead(sql))
}

// batch runs one statement over many parameter sets in a single Data API call, as BatchExecuteStatement does.
func (t *transport) batch(ctx context.Context, sql string, sets [][]driver.NamedValue) ([]executeResult, error) {
	built := make([][]parameter, 0, len(sets))
	for _, set := range sets {
		params, err := parameters(set)
		if err != nil {
			return nil, err
		}
		built = append(built, params)
	}
	body, _ := json.Marshal(batchRequest{
		ResourceArn: t.cfg.ResourceARN, SecretArn: t.cfg.SecretARN, Database: t.cfg.Database, SQL: named(sql),
		ParameterSets: built,
	})
	var out struct {
		UpdateResults []executeResult `json:"updateResults"`
	}
	return out.UpdateResults, t.read(ctx, pathBatch, body, &out, false)
}

func (t *transport) begin(ctx context.Context) (string, error) {
	body, _ := json.Marshal(txRequest{
		ResourceArn: t.cfg.ResourceARN, SecretArn: t.cfg.SecretARN, Database: t.cfg.Database,
	})
	var out struct {
		TransactionID string `json:"transactionId"`
	}
	return out.TransactionID, t.read(ctx, pathBegin, body, &out, true)
}

func (t *transport) commit(ctx context.Context, id string) error {
	return t.read(ctx, pathCommit, t.txBody(id), nil, false)
}

func (t *transport) rollback(ctx context.Context, id string) error {
	return t.read(ctx, pathRollback, t.txBody(id), nil, false)
}

func (t *transport) txBody(id string) []byte {
	body, _ := json.Marshal(txRequest{ResourceArn: t.cfg.ResourceARN, SecretArn: t.cfg.SecretARN, TransactionID: id})
	return body
}

// read calls one action through the retries and unmarshals its answer into out, which may be nil. replay says the
// action is a read or a BeginTransaction, which may be sent again after a lost answer.
func (t *transport) read(ctx context.Context, path string, body []byte, out any, replay bool) error {
	data, err := t.call(ctx, path, body, replay)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if json.Unmarshal(data, out) != nil {
		return fmt.Errorf("the Data API store %s sent an answer this driver could not read", t.cfg.Database)
	}
	return nil
}

// post signs and sends one request and gives back its answer, naming only the connection on a failure.
func (t *transport) post(ctx context.Context, path string, body []byte) (reply, error) {
	request, err := t.request(ctx, path, body)
	if err != nil {
		return reply{}, err
	}
	answer, err := t.cfg.Client.Do(request)
	if err != nil {
		return reply{}, newUnreachable(t.cfg.Database, err)
	}
	defer func() { _ = answer.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(answer.Body, answerLimit))
	if answer.StatusCode == http.StatusOK {
		t.heard.Store(t.cfg.Clock.Now().UnixNano())
	}
	return reply{status: answer.StatusCode, errorType: answer.Header.Get(headerErrorType), body: data}, nil
}

func (t *transport) request(ctx context.Context, path string, body []byte) (*http.Request, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, t.cfg.Endpoint+path, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("the Data API store %s could not build a request", t.cfg.Database)
	}
	request.Header.Set("Content-Type", "application/json")
	env := t.cfg.Env
	if token := env(keyToken); token != "" {
		request.Header.Set("X-Amz-Security-Token", token)
	}
	_, err = sigv4.SignHTTP(request, sigv4.Scope{
		AccessKey: env(keyAccess), Secret: env(keySecret), Region: t.cfg.Region, Service: Service,
		Time: t.cfg.Clock.Now(), NoChecksum: true,
	})
	if err != nil {
		return nil, fmt.Errorf("the Data API store %s could not sign a request", t.cfg.Database)
	}
	return request, nil
}

// isRead says a statement only reads, so sending it again cannot change data: it starts with SELECT and has no INTO.
func isRead(sql string) bool {
	upper := strings.ToUpper(sql)
	words := strings.Fields(upper)
	if len(words) == 0 || words[0] != "SELECT" || strings.Contains(upper, "NEXTVAL") || strings.Contains(upper, "SETVAL") {
		return false
	}
	return !slices.Contains(words, "INTO")
}
