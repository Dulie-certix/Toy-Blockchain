package validation

import (
	"strings"
	"toy-blockchain/blockchain"
	"toy-blockchain/mining"
)

// IsValid checks all invariants.
// Returns (true, -1) if valid, or (false, offendingIndex) on first failure.
func IsValid(bc *blockchain.Blockchain) (bool, int) {
	blocks := bc.BlocksCopy()

	if len(blocks) == 0 {
		return false, 0
	}

	// Check genesis separately
	genesis := blocks[0]
	if genesis.Hash != genesis.CalculateHash() {
		return false, 0
	}

	maxTx := genesis.MaxTransactions
	balances := make(map[string]int64)

	for i := 1; i < len(blocks); i++ {
		cur := blocks[i]
		prev := blocks[i-1]

		// 1. Hash integrity
		if cur.Hash != cur.CalculateHash() {
			return false, i
		}

		// 2. Chain linkage
		if cur.PreviousHash != prev.Hash {
			return false, i
		}

		// 3. Proof-of-Work — hash must meet the block's own declared difficulty
		if !strings.HasPrefix(cur.Hash, strings.Repeat("0", cur.Difficulty)) {
			return false, i
		}

		// 4. Difficulty must match what retargeting expects at this height
		expected := mining.Retarget(
			blocks[max(0, i-1-mining.RetargetInterval)].Timestamp,
			prev.Timestamp,
			prev.Difficulty,
		)
		// Only enforce retarget at retarget boundaries; otherwise carry forward.
		if i%mining.RetargetInterval == 0 {
			if cur.Difficulty != expected {
				return false, i
			}
		}

		// 5. MaxTransactions immutability
		if cur.MaxTransactions != maxTx {
			return false, i
		}

		// 6. Sequential index
		if cur.Index != prev.Index+1 {
			return false, i
		}

		// 7. Timestamp order
		if cur.Timestamp <= prev.Timestamp {
			return false, i
		}

		// 8. Max transactions per block
		if maxTx > 0 && len(cur.Transactions) > maxTx {
			return false, i
		}

		// 9. Ledger replay — detect overspend
		for _, tx := range cur.Transactions {
			if tx.Amount <= 0 {
				return false, i
			}
			if tx.Sender != blockchain.Faucet {
				// 10. Signature verification
				if !tx.Verify() {
					return false, i
				}
				if balances[tx.Sender] < tx.Amount {
					return false, i
				}
				balances[tx.Sender] -= tx.Amount
			}
			balances[tx.Recipient] += tx.Amount
		}
	}

	return true, -1
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
