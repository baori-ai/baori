package stepplan

import "strconv"

// ParkedID is the one id of a parked step: its run, its path and its attempt. Ticket answers, event deliveries,
// check-back reminders and front desk ticket checks are all keyed by it, so a step attempt is answered at most once
// whichever way its answer comes.
func ParkedID(runID, path string, attempt int) string {
	return runID + "/" + path + "/" + strconv.Itoa(attempt)
}
