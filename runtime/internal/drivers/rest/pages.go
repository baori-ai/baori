package rest

import (
	"context"
	"errors"
	"fmt"
)

// PageLimit is the most pages one listing reads, so a provider that keeps giving a next link cannot loop a call.
const PageLimit = 1000

// ErrPageLimit refuses a listing that gave more than PageLimit pages.
var ErrPageLimit = errors.New("the listing gave more pages than the limit")

// Pages sends first, then each request page gives back from the answer before it, until page gives none: an Azure
// nextLink, a Google pageToken or a DigitalOcean links.pages.next. A next link is an absolute address on the client's
// host or a path under Base.
func (c *Client) Pages(ctx context.Context, first Request, page func(Answer) (*Request, error)) error {
	next := &first
	for range PageLimit {
		answer, err := c.Do(ctx, *next)
		if err != nil {
			return err
		}
		next, err = page(answer)
		if err != nil || next == nil {
			return err
		}
	}
	return fmt.Errorf("%w: %s %s gave more than %d", ErrPageLimit, c.Provider, first.Path, PageLimit)
}
