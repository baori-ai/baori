package store

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// The states a run's delivery moves through: pending until an attempt reaches the receiver, then sent, or failed
// once the attempts are used up or a failure stops them.
const (
	DeliveryPending = "pending"
	DeliverySent    = "sent"
	DeliveryFailed  = "failed"
)

// Delivery is the outbox of one run: the address name the caller picked with Baori-Deliver-To, and how sending the
// run's outcome there stands. It holds the address name only; the url and the secret name are read from the entries
// table at send time, never cached on the run.
type Delivery struct {
	// Address is the declared delivery address name the caller picked.
	Address string `json:"address"`
	// ID is the stable delivery id sent as Baori-Delivery on every attempt, derived from the run id and the address
	// name, so a receiver dedupes on it.
	ID string `json:"id,omitempty"`
	// State is pending, sent or failed; empty while the run has not ended.
	State string `json:"state,omitempty"`
	// Attempts counts the attempts armed so far; a deliver wake whose attempt number differs does nothing.
	Attempts int `json:"attempts,omitempty"`
	// NextAt is when the next attempt is due, zero when none is.
	NextAt time.Time `json:"nextAt,omitzero"`
	// LastFailure is one sentence naming the address name and a fixed failure class, never a body, an IP or a secret.
	LastFailure string `json:"lastFailure,omitempty"`
}

// DeliveryID is the stable delivery id of a run and an address name: the same on every attempt, so a receiver
// dedupes on it, and different for another run or another address.
func DeliveryID(runID, address string) string {
	sum := sha256.Sum256([]byte(runID + "\n" + address))
	return "dlv_" + hex.EncodeToString(sum[:16])
}

// NewDelivery is the delivery a run starts with: nil when the caller picked no address, else the address name and
// its stable id, not yet pending.
func NewDelivery(runID, address string) *Delivery {
	if address == "" {
		return nil
	}
	return &Delivery{Address: address, ID: DeliveryID(runID, address)}
}
