package sources

import (
	"fmt"
	"syscall"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// DefaultFloor is what the state volume keeps free beside every upload under way: the policy history, the ledger and
// the build records are written there too.
const DefaultFloor int64 = 1 << 30

// Reserve reserves size bytes of the state volume for one upload, or refuses with state-not-writable when the volume
// would keep less than Floor free beside every upload already reserved. The function it gives ends the reservation.
func (s *Store) Reserve(size int64) (func(), error) {
	free, err := s.free(s.root)
	if err != nil {
		return nil, fmt.Errorf("reading the free space of the source folder: %w", chain.Refuse(chain.CodeStateNotWritable))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	room := int64(min(free, 1<<62))
	if room-s.reserved-size < s.Floor {
		return nil, chain.Refuse(chain.CodeStateNotWritable)
	}
	s.reserved += size
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.reserved -= size
	}, nil
}

// freeBytes is how many bytes the volume holding dir has free for an unprivileged writer.
func freeBytes(dir string) (uint64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(dir, &stat); err != nil {
		return 0, err
	}
	return stat.Bavail * uint64(stat.Bsize), nil //nolint:gosec,nolintlint // a block size is never negative
}

var _ Roomy = (*Store)(nil)
