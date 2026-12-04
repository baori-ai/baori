// Package parentwatch ends a guard that baori dev started once baori dev is gone: its standard input closes or its
// parent process changes. A guard started without --parent-pid watches nothing.
package parentwatch

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Every is how often a guard started with --parent-pid looks at who its parent is.
const Every = time.Second

// Take reads out --parent-pid <pid>, which only baori dev passes: the pid of the process that started the guard. It
// gives zero when the flag is absent, so a production guard watches nothing.
func Take(args []string) (int, []string, error) {
	var rest []string
	parent := 0
	for i := 0; i < len(args); i++ {
		name, value, joined := strings.Cut(strings.TrimLeft(args[i], "-"), "=")
		if !strings.HasPrefix(args[i], "-") || name != "parent-pid" {
			rest = append(rest, args[i])
			continue
		}
		if !joined && i+1 < len(args) {
			i++
			value = args[i]
		}
		pid, err := strconv.Atoi(value)
		if err != nil || pid <= 0 {
			return 0, nil, fmt.Errorf("guard serve: --parent-pid takes the process number of the program that started the "+
				"guard, found %q", value)
		}
		parent = pid
	}
	return parent, rest, nil
}

// Watch gives a context that ends when the given one does, when in reaches its end, or when the guard's parent is no
// longer the process it was started by. Zero is no watch: ctx is given back and a closed standard input changes
// nothing.
func Watch(ctx context.Context, parent int, in io.Reader, ppid func() int, every time.Duration,
) (context.Context, context.CancelFunc) {
	if parent == 0 {
		return ctx, func() {}
	}
	watched, cancel := context.WithCancel(ctx)
	go func() {
		_, _ = io.Copy(io.Discard, in)
		cancel()
	}()
	go func() {
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			select {
			case <-watched.Done():
				return
			case <-tick.C:
				if ppid() != parent {
					cancel()
					return
				}
			}
		}
	}()
	return watched, cancel
}
