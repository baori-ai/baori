package store

import "errors"

// ErrNoReRead marks a re-read completed that was never planned, or that another guard completed first.
var ErrNoReRead = errors.New("no re-read of this knowledge set is planned")

// ReRead is the planned re-read of a knowledge set after its embedding model changed: the set, the model its stored
// vectors were made with, the model it is pinned to now and the copy its sources are read into under that model.
type ReRead struct {
	Set  string `json:"set"`
	From string `json:"from"`
	To   string `json:"to"`
	Copy string `json:"copy"`
}

// ReReadCopy is the set name a re-read of a set under a model is read into, beside the set searches still read.
func ReReadCopy(set, model string) string {
	return set + "@" + model
}
