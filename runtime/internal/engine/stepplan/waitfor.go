package stepplan

// CodeWaitExpired starts the error of a waitFor step whose deadline passed before its event came.
const CodeWaitExpired = "wait_expired"

// WaitClaimTool is the claim namespace one store.ClaimUnique write settles a parked waitFor attempt under, keyed by
// its run, its path and its attempt.
const WaitClaimTool = "waitFor"

// WaitDeadlineHolder is the operation id the deadline claims a waitFor attempt with. An arrival claims with its own
// id, so a loser tells which one won by claiming again as the deadline: the holder alone is told yes, and a key
// already held is never taken by that second claim.
const WaitDeadlineHolder = "deadline"

// WaitArrivalPrefix starts the operation id an arriving event claims a waitFor attempt with.
const WaitArrivalPrefix = "event-"

// WaitDeadlineKey names the deadline in the marker a parked waitFor step keeps as its output: an additive field that
// a step parked before deadlines keeps empty, so it never expires.
const WaitDeadlineKey = "deadline"
