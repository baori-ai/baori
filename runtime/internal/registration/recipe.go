// Package registration tells a vendor where to send a connection's webhook and which events, through the vendor's own
// webhook API as the connector package declares it, signed in with the connection's existing credential and only over
// the connection's fenced network. It finds an existing registration by its address and updates it, so registering
// twice never makes two; it reports a registration that misses an event or points at an old address, and names the
// scope a refusal asks for. A secret the vendor issues is handed back to be kept, and never written to an answer.
package registration

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// The ways a recipe sends a registration's fields.
const (
	EncodingJSON = "json"
	EncodingForm = "form"
)

// Operation is one call of a vendor's webhook API: the method and the path under the recipe's server, where {id}
// stands for the registration's id.
type Operation struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

// Recipe is how a vendor registers a webhook, as its connector package declares it: the list, create and update
// operations, where the list's items are, the field names of a registration's address, events, id and any secret the
// vendor issues, and the scope or permission the vendor's page says the calls need.
type Recipe struct {
	Server   string    `json:"server"`
	List     Operation `json:"list"`
	Create   Operation `json:"create"`
	Update   Operation `json:"update"`
	Items    string    `json:"items,omitempty"`
	Encoding string    `json:"encoding"`
	Address  string    `json:"address"`
	Events   string    `json:"events"`
	ID       string    `json:"id"`
	Secret   string    `json:"secret,omitempty"`
	Scope    string    `json:"scope"`
}

// ErrRecipe marks a recipe a package declared incompletely.
var ErrRecipe = errors.New("the webhook registration of this package is incomplete")

// ParseRecipe reads a recipe and checks it names every operation and field it needs.
func ParseRecipe(data []byte) (Recipe, error) {
	var recipe Recipe
	if err := json.Unmarshal(data, &recipe); err != nil {
		return Recipe{}, fmt.Errorf("%w: %w", ErrRecipe, err)
	}
	needed := []string{
		recipe.Server, recipe.List.Method, recipe.List.Path, recipe.Create.Method, recipe.Create.Path,
		recipe.Update.Method, recipe.Update.Path, recipe.Address, recipe.Events, recipe.ID, recipe.Scope,
	}
	if slices.Contains(needed, "") {
		return Recipe{}, fmt.Errorf("%w: name the server, the list, create and update operations, the address, "+
			"events and id fields, and the scope", ErrRecipe)
	}
	if recipe.Encoding != EncodingJSON && recipe.Encoding != EncodingForm {
		return Recipe{}, fmt.Errorf("%w: its encoding is %q; use json or form", ErrRecipe, recipe.Encoding)
	}
	return recipe, nil
}

// Want is the registration a build names: the guard's public address of the route and the events it subscribes to.
type Want struct {
	Address string
	Events  []string
}

// The states a registration is in.
const (
	StateRegistered = "registered"
	StateDrift      = "drift"
	StateMissing    = "missing"
	StateRefused    = "refused"
	StateFailed     = "failed"
)

// State is what the vendor holds for a connection's webhook, as doctor and baori connect show it. Issued is a secret
// the vendor sent back on creating the registration; it is never written into an answer.
type State struct {
	State      string   `json:"state"`
	Missing    []string `json:"missing,omitempty"`
	OldAddress string   `json:"oldAddress,omitempty"`
	Scope      string   `json:"scope,omitempty"`
	Status     int      `json:"status,omitempty"`
	Reason     string   `json:"reason,omitempty"`
	Created    bool     `json:"created,omitempty"`
	Updated    bool     `json:"updated,omitempty"`
	Stored     bool     `json:"stored,omitempty"`
	Issued     string   `json:"-"`
}
