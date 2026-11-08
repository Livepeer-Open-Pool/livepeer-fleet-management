// Package clock is the pool's one clock: the real one, or, on a local test
// chain, the real one moved ahead, so a test stack can close a week without
// waiting for it.
package clock

import (
	"fmt"
	"time"
)

// LocalTestChain is the chain id anvil and hardhat give a local chain by
// default, the devnet's included.
const LocalTestChain = 31337

// New answers the pool's clock: real, moved ahead by offset. payoutChain is
// the chain the pool pays on, zero when it pays nothing. A nonzero offset is
// refused unless that is the local test chain, so a pool that pays real money
// never closes a week early.
func New(offset time.Duration, payoutChain int64, real func() time.Time) (func() time.Time, error) {
	if offset == 0 {
		return real, nil
	}
	if payoutChain != LocalTestChain {
		return nil, fmt.Errorf("pool config: clock_offset moves the pool's clock ahead, which only a pool paying on the local test chain (payouts chain_id %d) may do", LocalTestChain)
	}
	return func() time.Time { return real().Add(offset) }, nil
}
