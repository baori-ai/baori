package inbox

import "sync"

// lessonLocks takes a lesson's answers one at a time in this guard. Each lesson's lock lives only while an answer
// holds or waits on it, so a long-running guard keeps no entry per lesson it ever answered. Across guard replicas on
// one run database the store's compare-and-set agrees one answer, and Applier.Apply is keyed by the lesson id, so a
// data lesson written by two replicas at once is written once.
type lessonLocks struct {
	mu   sync.Mutex
	held map[string]*lessonLock
}

type lessonLock struct {
	sync.Mutex
	users int
}

func (l *lessonLocks) hold(lesson string) func() {
	l.mu.Lock()
	lock, there := l.held[lesson]
	if !there {
		lock = &lessonLock{}
		l.held[lesson] = lock
	}
	lock.users++
	l.mu.Unlock()
	lock.Lock()
	return func() {
		lock.Unlock()
		l.mu.Lock()
		defer l.mu.Unlock()
		lock.users--
		if lock.users == 0 {
			delete(l.held, lesson)
		}
	}
}

func (l *lessonLocks) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.held)
}
