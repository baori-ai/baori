package paged

import (
	"context"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/pages"
)

// ErrNotARead marks a loop over a tool that writes: a loop's items come only from a read tool.
var ErrNotARead = errors.New("a loop takes its items only from a read tool")

// ErrNotAListAnswer marks a read tool with no pages block whose answer is not a list.
var ErrNotAListAnswer = errors.New("the read tool's answer is not a list")

// Call calls a connector tool with an input and gives its answer.
type Call func(ctx context.Context, tool connections.Tool, input any) (any, error)

// onePage is the items field a read tool with no pages block is read under: its whole answer is the one page.
const onePage = "items"

// FromTool reads a loop's items from a connector read tool: page by page when the tool has a pages block, else its
// whole answer, which must be a list, as one page. Items are keyed by keyField, else by the pages block's id. A size
// above zero is sent as the page size of a tool that declares a page size field, as guard serve --page-size says.
func FromTool(tool connections.Tool, call Call, input map[string]any, keyField string, size int) (*Source, error) {
	if tool.Access != "read" {
		return nil, ErrNotARead
	}
	reader := pages.Reader{Input: input}
	shaped := tool.Pages
	if shaped == nil {
		reader.Fields = pages.Fields{Items: onePage}
	} else {
		reader.Fields = pages.Fields{
			Bookmark: shaped.Bookmark, Next: shaped.Next, Items: shaped.Items, Done: shaped.Done, Size: shaped.Size,
		}
		keyField = firstOf(keyField, shaped.ID)
		reader.PageSize = pages.SizeFor(reader.Fields, size)
	}
	reader.Call = func(ctx context.Context, input map[string]any) (map[string]any, error) {
		answer, err := call(ctx, tool, input)
		if err != nil {
			return nil, err
		}
		if shaped == nil {
			list, ok := answer.([]any)
			if !ok {
				return nil, fmt.Errorf("%w: it is %T", ErrNotAListAnswer, answer)
			}
			return map[string]any{onePage: list}, nil
		}
		fields, _ := answer.(map[string]any)
		return fields, nil
	}
	return New(reader, keyField)
}

func firstOf(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
