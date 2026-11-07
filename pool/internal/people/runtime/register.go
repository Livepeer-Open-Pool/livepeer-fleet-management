package runtime

import (
	"context"
	"time"
)

// Repeat runs each pass once at the start and then on each tick, until ctx
// ends: the people's work with fleet control that waits for it to answer,
// such as registering members' servers it did not take at approval.
func Repeat(ctx context.Context, tick <-chan time.Time, passes ...func(context.Context)) {
	for {
		for _, pass := range passes {
			pass(ctx)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
	}
}
