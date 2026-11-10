package anthropic

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/models"
)

type usage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
}

// streamEvent is the part of one Messages stream event this adapter reads. Nothing else of the body is kept.
type streamEvent struct {
	Type    string `json:"type"`
	Index   int    `json:"index"`
	Message struct {
		Usage usage `json:"usage"`
	} `json:"message"`
	ContentBlock struct {
		Type string `json:"type"`
		Name string `json:"name"`
	} `json:"content_block"`
	Delta struct {
		Type        string `json:"type"`
		PartialJSON string `json:"partial_json"`
		StopReason  string `json:"stop_reason"`
	} `json:"delta"`
	Usage *usage `json:"usage"`
}

// streamed is what a Messages stream has told so far: the counts, the answer's text and whether it ended.
type streamed struct {
	answer   models.Answer
	tool     int
	text     strings.Builder
	stop     string
	counted  bool
	finished bool
}

func (s *streamed) read(frame models.Frame, onText func(string)) (bool, error) {
	var event streamEvent
	if err := json.Unmarshal(frame.Data, &event); err != nil {
		return false, errNotJSON
	}
	switch event.Type {
	case "message_start":
		s.started(event.Message.Usage)
	case "content_block_start":
		s.block(event)
	case "content_block_delta":
		s.delta(event, onText)
	case "message_delta":
		s.ending(event)
	case "message_stop":
		s.finished = true
		return true, nil
	case "error":
		return false, errStreamError
	}
	return false, nil
}

// block notes which content block is the answer tool's.
func (s *streamed) block(event streamEvent) {
	if event.ContentBlock.Type == "tool_use" && event.ContentBlock.Name == tool {
		s.tool = event.Index + 1
	}
}

// ending reads the stop reason and the final output count, the usage frame a broken stream may still have sent.
func (s *streamed) ending(event streamEvent) {
	s.stop = event.Delta.StopReason
	if event.Usage != nil {
		s.answer.TokensOut, s.counted = event.Usage.OutputTokens, true
	}
}

func (s *streamed) started(u usage) {
	s.answer.TokensIn, s.answer.TokensOut = u.InputTokens, u.OutputTokens
	s.answer.CacheWrite, s.answer.CacheRead = u.CacheCreationInputTokens, u.CacheReadInputTokens
}

// delta hands on a piece of the answer tool's input, and nothing of any other block.
func (s *streamed) delta(event streamEvent, onText func(string)) {
	if s.tool != event.Index+1 || event.Delta.Type != "input_json_delta" || event.Delta.PartialJSON == "" {
		return
	}
	s.text.WriteString(event.Delta.PartialJSON)
	onText(event.Delta.PartialJSON)
}

var (
	errNotJSON     = errors.New("not json")
	errStreamError = errors.New("stream error")
)

// decodeStream reads a Messages stream, handing each piece of the answer tool's input to onText as it arrives. A
// stream that breaks before its end is a timeout, counted at its most, unless the final usage frame arrived.
func decodeStream(ctx context.Context, from io.Reader, onText func(string)) models.Answer {
	s := &streamed{}
	err := models.ReadFrames(from, func(frame models.Frame) (bool, error) { return s.read(frame, onText) })
	switch {
	case errors.Is(err, errNotJSON):
		return models.Answer{Outcome: models.OutcomeTransient, Reason: "the stream from " + Host + " was not JSON"}
	case errors.Is(err, errStreamError):
		return models.Answer{Outcome: models.OutcomeTransient, Reason: "the stream from " + Host + " gave an error"}
	case err != nil || !s.finished:
		return broken(ctx, s)
	}
	result := s.answer
	result.Outcome = models.OutcomeAnswered
	if s.stop == cut {
		result.Outcome, result.Reason = models.OutcomeInvalid, "the answer was cut off at its most output tokens"
		return result
	}
	if s.tool == 0 || json.Unmarshal([]byte(s.text.String()), &result.Output) != nil {
		result.Outcome, result.Output = models.OutcomeInvalid, nil
		result.Reason = "the answer held no " + tool + " tool call"
	}
	return result
}

func broken(ctx context.Context, s *streamed) models.Answer {
	if ctx.Err() != nil {
		return failed(ctx, ctx.Err())
	}
	if s.counted {
		answer := s.answer
		answer.Outcome, answer.Reason = models.OutcomeTransient, models.ErrStreamBroken.Error()
		return answer
	}
	return models.Answer{Outcome: models.OutcomeTimeout, Reason: models.ErrStreamBroken.Error()}
}
