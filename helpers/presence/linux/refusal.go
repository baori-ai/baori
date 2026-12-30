package main

import "errors"

// refusal is a no as the protocol answers it: a code and a sentence for the person.
type refusal struct {
	code     string
	sentence string
}

func (no refusal) Error() string { return no.sentence }

func deviceFailed(sentence string) refusal { return refusal{"device-failed", sentence} }

func noKey(sentence string) refusal { return refusal{"no-key", sentence} }

// refusalFor is the refusal an error stands for. Any other error could hold a path or a word of the library, so the
// person gets a plain sentence instead.
func refusalFor(err error) refusal {
	var no refusal
	if errors.As(err, &no) {
		return no
	}
	return deviceFailed("The hardware key could not be used. Connect it again, then try again.")
}

func cancelled() refusal { return refusal{"cancelled", "You cancelled, so nothing was signed."} }

func timedOut() refusal {
	return refusal{"timed-out", "Nobody confirmed in time, so nothing was signed."}
}

func badRequest() refusal {
	return refusal{"bad-request", "The helper was asked something it cannot read. Update Baori and the helper."}
}

func badPayload() refusal {
	return refusal{"payload-refused", "The bytes to sign are not what they were said to be, so nothing was signed."}
}
