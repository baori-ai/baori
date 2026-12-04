package store

// runCodeWords are the catalog descriptions of the error codes a run ends with, the same sentences as the table "Run
// error codes" of docs/modules/guard/error-catalog.md.
func runCodeWords() map[string]string {
	return map[string]string{
		"output_invalid":     "The agent's output did not match its output schema, so it was held back and not stored.",
		"worker_unreachable": "The guard could not reach the worker that runs the agent's code.",
		"store_failed":       "The guard could not write the run to its store.",
		"guard_stopped":      "The run was cut off while it was still working, and it could not be resumed.",
		"tool_failed": "A step failed, a gate could not be checked or a write was refused, and its line has no " +
			"failure handling left.",
		ReasonInterrupted: "The guard stopped while the run was running, and the run was not resumed.",
		"ticket_expired": "A slow tool's ticket deadline passed with no answer, and its line has no failure " +
			"handling left.",
		"budget_reached": "The run reached its budget or its agent's month budget, so it ended before its next step.",
		"output_failed":  "The worker answered, but not with the agent's output, so the run ended with no result.",
	}
}

// NoDescription is what the codes list says of a code the catalog does not describe.
const NoDescription = "No catalog description for this code."

// Describe gives a run error code's catalog description, or NoDescription for a code the catalog does not hold.
func Describe(code string) string {
	if words, ok := runCodeWords()[code]; ok {
		return words
	}
	return NoDescription
}
