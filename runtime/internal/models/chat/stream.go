package chat

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/models"
)

// done is the data of the frame that ends a Chat Completions stream.
const done = "[DONE]"

var errNotJSON = errors.New("not json")

func streamOptions(req models.Request) *options {
	if req.OnText == nil {
		return nil
	}
	return &options{IncludeUsage: true}
}

// chunk is the part of one stream frame this adapter reads. Nothing else of the body is kept.
type chunk struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Delta        struct {
			ToolCalls []struct {
				Index    int `json:"index"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

// streamed is what a stream has told so far: the counts, the answer's arguments and how it finished.
type streamed struct {
	answer   models.Answer
	tool     int
	text     strings.Builder
	finish   string
	counted  bool
	finished bool
}

func (s *streamed) read(frame models.Frame, onText func(string)) (bool, error) {
	if string(frame.Data) == done {
		s.finished = true
		return true, nil
	}
	var part chunk
	if err := json.Unmarshal(frame.Data, &part); err != nil {
		return false, errNotJSON
	}
	if part.Usage != nil {
		s.answer.TokensIn, s.answer.TokensOut = part.Usage.PromptTokens, part.Usage.CompletionTokens
		s.counted = true
	}
	for _, choice := range part.Choices {
		if choice.FinishReason != "" {
			s.finish = choice.FinishReason
		}
		for _, call := range choice.Delta.ToolCalls {
			if call.Function.Name == tool {
				s.tool = call.Index + 1
			}
			if s.tool == call.Index+1 && call.Function.Arguments != "" {
				s.text.WriteString(call.Function.Arguments)
				onText(call.Function.Arguments)
			}
		}
	}
	return false, nil
}

// decodeStream reads a Chat Completions stream, handing each piece of the answer function's arguments to onText as
// it arrives. A stream that breaks before [DONE] is a timeout, counted at its most, unless its usage frame arrived.
func (c *Client) decodeStream(ctx context.Context, from io.Reader, onText func(string)) (models.Answer, bool) {
	s := &streamed{}
	err := models.ReadFrames(from, func(frame models.Frame) (bool, error) { return s.read(frame, onText) })
	if errors.Is(err, errNotJSON) {
		return models.Answer{Outcome: models.OutcomeTransient, Reason: "the stream from " + c.Named + " was not JSON"},
			false
	}
	if err != nil || !s.finished {
		return c.broken(ctx, s), s.counted
	}
	result := s.answer
	switch {
	case s.finish == cut:
		result.Outcome, result.Reason = models.OutcomeInvalid, "the answer was cut off at its most output tokens"
	case s.tool == 0 || json.Unmarshal([]byte(s.text.String()), &result.Output) != nil:
		result.Outcome, result.Output = models.OutcomeInvalid, nil
		result.Reason = "the answer held no " + tool + " function call"
	default:
		result.Outcome = models.OutcomeAnswered
	}
	return result, s.counted
}

func (c *Client) broken(ctx context.Context, s *streamed) models.Answer {
	if ctx.Err() != nil {
		return c.failed(ctx, ctx.Err())
	}
	if s.counted {
		answer := s.answer
		answer.Outcome, answer.Reason = models.OutcomeTransient, models.ErrStreamBroken.Error()
		return answer
	}
	return models.Answer{Outcome: models.OutcomeTimeout, Reason: models.ErrStreamBroken.Error()}
}
