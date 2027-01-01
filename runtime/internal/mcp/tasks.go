package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entrywait"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// TasksVersion is the MCP version that defines tasks. A client that asks for it is answered with it and calls a slow
// tool as a task; a client on ProtocolVersion is answered the run id and its follow links.
const TasksVersion = "2025-11-25"

// The task statuses of the MCP tasks utility, and how often a client is asked to poll, in milliseconds.
const (
	TaskWorking   = "working"
	TaskCompleted = "completed"
	TaskFailed    = "failed"
	TaskCancelled = "cancelled"
	pollInterval  = 2000
	taskTTL       = time.Hour
	relatedTask   = "io.modelcontextprotocol/related-task"
	codeInternal  = -32603
	codeNoTask    = -32602
	keyTools      = "tools"
)

type probe struct{}

// Probing says a request asks for a run as it stands, with no wait: a task status read.
func Probing(ctx context.Context) bool {
	marked, _ := ctx.Value(probe{}).(bool)
	return marked
}

// The fields of a probed answer that hold the run's own times, as RFC 3339 text.
const (
	KeyCreatedAt     = "createdAt"
	KeyLastUpdatedAt = "lastUpdatedAt"
)

// Task is a task as tasks/get and a task-augmented tools/call give it. The task id is the run id, and
// its times are the run's. A task lives taskTTL from its creation, whatever ttl the caller asked for, as MCP allows a
// receiver; the run goes on past it and stays readable on the run API.
type Task struct {
	TaskID        string `json:"taskId"`
	Status        string `json:"status"`
	StatusMessage string `json:"statusMessage,omitempty"`
	CreatedAt     string `json:"createdAt"`
	LastUpdatedAt string `json:"lastUpdatedAt"`
	TTL           int64  `json:"ttl"`
	PollInterval  int    `json:"pollInterval"`
}

// Execution says a tool may be called as a task.
type Execution struct {
	TaskSupport string `json:"taskSupport"`
}

func negotiated(params json.RawMessage) string {
	var asked struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if json.Unmarshal(params, &asked) == nil && asked.ProtocolVersion == TasksVersion {
		return TasksVersion
	}
	return ProtocolVersion
}

func capabilities(version string) map[string]any {
	found := map[string]any{keyTools: map[string]any{}}
	if version == TasksVersion {
		found["tasks"] = map[string]any{"requests": map[string]any{keyTools: map[string]any{"call": map[string]any{}}}}
	}
	return found
}

func taskStatus(status string) string {
	switch status {
	case store.RunCompleted:
		return TaskCompleted
	case store.RunStopped:
		return TaskCancelled
	case store.RunFailed, store.RunSkipped:
		return TaskFailed
	}
	return TaskWorking
}

func newTask(runID string, answer map[string]any) Task {
	text := func(key string) string {
		found, _ := answer[key].(string)
		return found
	}
	return Task{
		TaskID: runID, Status: taskStatus(text("status")), StatusMessage: text("status"),
		CreatedAt: text(KeyCreatedAt), LastUpdatedAt: text(KeyLastUpdatedAt),
		TTL: taskTTL.Milliseconds(), PollInterval: pollInterval,
	}
}

// outlived says a task's ttl has passed, counted from when its run was created.
func outlived(answer map[string]any, now func() time.Time) bool {
	text, _ := answer[KeyCreatedAt].(string)
	created, err := time.Parse(time.RFC3339Nano, text)
	if now == nil {
		now = time.Now
	}
	return err != nil || !now().Before(created.Add(taskTTL))
}

type taskParams struct {
	TaskID string `json:"taskId"`
}

// standing reads a run as it stands through Finish, its status card first; it says false when the caller may not
// read the run, there is none, or the task has outlived its ttl.
func standing(r *http.Request, c call, runID string) (map[string]any, bool) {
	if c.backend.Finish == nil || runID == "" {
		return nil, false
	}
	probed := r.Clone(context.WithValue(r.Context(), probe{}, true))
	probed.Header.Del("Prefer")
	answer, ok := answerOf(c.backend.Finish(probed, runID), runID)
	return answer, ok && !outlived(answer, c.backend.Now)
}

func answerOf(value any, runID string) (map[string]any, bool) {
	data, _ := json.Marshal(value)
	var answer map[string]any
	if json.Unmarshal(data, &answer) != nil || answer["runId"] != runID {
		return nil, false
	}
	return answer, true
}

func getTask(w http.ResponseWriter, r *http.Request, c call) {
	var params taskParams
	_ = json.Unmarshal(c.req.Params, &params)
	answer, ok := standing(r, c, params.TaskID)
	if !ok {
		fail(w, c.req.ID, codeNoTask, "this caller has no task "+params.TaskID)
		return
	}
	write(w, c.req.ID, newTask(params.TaskID, answer), nil)
}

// taskResult waits for the task's run within the guard's wait cap and gives its tool result; a run still going at
// the cap is answered with an error naming the task and its follow links, never a silent wait.
func taskResult(w http.ResponseWriter, r *http.Request, c call) {
	var params taskParams
	_ = json.Unmarshal(c.req.Params, &params)
	if _, ok := standing(r, c, params.TaskID); !ok {
		fail(w, c.req.ID, codeNoTask, "this caller has no task "+params.TaskID)
		return
	}
	waiting := r.Clone(r.Context())
	waiting.Header.Set("Prefer", "wait=60")
	answer, _ := answerOf(c.backend.Finish(waiting, params.TaskID), params.TaskID)
	status, _ := answer["status"].(string)
	if !entrywait.Finished(status) {
		write(w, c.req.ID, nil, &rpcError{
			Code: codeInternal, Message: "the task is still working; poll tasks/get",
			Data: map[string]any{
				"taskId": params.TaskID, "status": TaskWorking,
				"follow": entrywait.Follow(params.TaskID),
			},
		})
		return
	}
	text, _ := json.Marshal(answer)
	result := toolResult(string(text), status != store.RunCompleted)
	result["_meta"] = map[string]any{relatedTask: map[string]string{"taskId": params.TaskID}}
	write(w, c.req.ID, result, nil)
}

// toolResult is a tools/call result of one text item.
func toolResult(text string, failed bool) map[string]any {
	return map[string]any{"content": []map[string]string{{"type": "text", "text": text}}, "isError": failed}
}

// followed adds the follow links to the answer of a run that has not finished, for a client with no tasks.
func followed(text, runID string) string {
	var answer map[string]any
	if json.Unmarshal([]byte(text), &answer) != nil {
		return text
	}
	status, _ := answer["status"].(string)
	if entrywait.Finished(status) || answer["follow"] != nil {
		return text
	}
	answer["follow"] = entrywait.Follow(runID)
	data, _ := json.Marshal(answer)
	return string(data)
}
