package mining

import (
	"strings"
	"time"
	"toy-blockchain/block"
)

type MineResult struct {
	Nonce    int
	Attempts int
	Elapsed  time.Duration
	Hash     string
}

func Mine(b *block.Block, difficulty int) MineResult {
	target := strings.Repeat("0", difficulty)
	start := time.Now()
	attempts := 0

	for {
		b.Hash = b.CalculateHash()
		attempts++
		if strings.HasPrefix(b.Hash, target) {
			return MineResult{
				Nonce:    b.Nonce,
				Attempts: attempts,
				Elapsed:  time.Since(start),
				Hash:     b.Hash,
			}
		}
		if b.Nonce == int(^uint(0)>>1) {
			return MineResult{}
		}
		b.Nonce++
	}
}
