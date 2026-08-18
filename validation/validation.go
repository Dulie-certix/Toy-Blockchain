package validation

import (
	"strings"
	"toy-blockchain/blockchain"
	"toy-blockchain/mining"
)

// IsValid checks all 6 invariants.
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

		// 3. Proof-of-Work
		if !strings.HasPrefix(cur.Hash, strings.Repeat("0", mining.ActiveDifficulty)) {
			return false, i
		}

		// 4. Index and timestamp order
		if cur.Index != prev.Index+1 {
			return false, i
		}
		if cur.Timestamp <= prev.Timestamp {
			return false, i
		}

		// 5. Ledger replay — detect overspend
		for _, tx := range cur.Transactions {
			if tx.Amount <= 0 {
				return false, i
			}
			if tx.Sender != blockchain.Faucet {
				// 6. Signature verification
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
