// Package jsonanswer writes the JSON answers of the guard's operator routes: a value, or a sentence with the status
// its error maps to.
package jsonanswer

import (
	"encoding/json"
	"net/http"
)

// Write writes a value as JSON with a status.
func Write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// Sentence is an error answer: one sentence, never a stack or a secret.
func Sentence(text string) map[string]string {
	return map[string]string{"error": text}
}

// Answer writes the value with 200, or the error's sentence with the status statusOf maps it to.
func Answer(w http.ResponseWriter, value any, err error, statusOf func(error) int) {
	if err != nil {
		Write(w, statusOf(err), Sentence(err.Error()))
		return
	}
	Write(w, http.StatusOK, value)
}
