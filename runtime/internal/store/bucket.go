package store

import "time"

// Take is one look at a rate limit bucket: its id, one token every interval, room for burst tokens, the time, and
// whether the look spends a token or only checks for one.
type Take struct {
	ID       string
	Interval time.Duration
	Burst    int
	Now      time.Time
	Spend    bool
}

// Taken says whether the bucket held a token, and how long to wait when it did not.
type Taken struct {
	OK   bool
	Wait time.Duration
}

// Spent is the one rule of a bucket kept as the time it is full again: a take moves that time one interval on, and is
// refused while it would sit more than burst minus one intervals ahead. It gives the new full time, which is the old
// one when nothing was spent, and the answer. A bucket that was not held, or is full by now, starts from now.
func Spent(fullAt time.Time, held bool, take Take) (time.Time, Taken) {
	if !held || fullAt.Before(take.Now) {
		fullAt = take.Now
	}
	ahead := fullAt.Sub(take.Now)
	room := time.Duration(take.Burst-1) * take.Interval
	if ahead > room {
		return fullAt, Taken{Wait: ahead - room}
	}
	if take.Spend {
		fullAt = fullAt.Add(take.Interval)
	}
	return fullAt, Taken{OK: true}
}
