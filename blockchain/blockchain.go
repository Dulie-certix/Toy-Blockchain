package blockchain

import (
	"errors"
	"strings"
	"time"
	"toy-blockchain/block"
	"toy-blockchain/mining"
	"toy-blockchain/transaction"
)

const Faucet = "FAUCET"

type Blockchain struct {
	Blocks  []block.Block
	Pending []transaction.Transaction
}

// Create a Blockchain
func NewBlockchain() *Blockchain {
	genesis := block.NewGenesisBlock()
	return &Blockchain{
		Blocks:  []block.Block{genesis},
		Pending: []transaction.Transaction{},
	}
}

// Get leatst block Index
func (bc *Blockchain) GetLatestBlock() block.Block {
	return bc.Blocks[len(bc.Blocks)-1]
}

// GetBalance replays the chain to compute balance for a user.
func (bc *Blockchain) GetBalance(user string) int64 {
	var balance int64
	for _, b := range bc.Blocks {
		for _, tx := range b.Transactions {
			if tx.Sender == user {
				balance -= tx.Amount
			}
			if tx.Recipient == user {
				balance += tx.Amount
			}
		}
	}
	return balance
}

// AddTransaction validates and adds a transaction to the pending pool.
func (bc *Blockchain) AddTransaction(tx transaction.Transaction) error {
	if tx.Sender == "" || tx.Recipient == "" {
		return errors.New("sender and recipient required")
	}
	if tx.Amount <= 0 {
		return errors.New("amount must be positive")
	}
	if tx.Sender != Faucet {
		if !tx.Verify() {
			return errors.New("invalid transaction signature")
		}
		if bc.GetBalance(tx.Sender) < tx.Amount {
			return errors.New("insufficient balance")
		}
	}
	bc.Pending = append(bc.Pending, tx)
	return nil
}

// MineBlock mines all pending transactions into a new block.
func (bc *Blockchain) MineBlock() (mining.MineResult, error) {
	if len(bc.Pending) == 0 {
		return mining.MineResult{}, errors.New("no pending transactions to mine")
	}
	latest := bc.GetLatestBlock()
	newBlock := block.Block{
		Index:        latest.Index + 1,
		Timestamp:    time.Now().Unix(),
		Transactions: bc.Pending,
		PreviousHash: latest.Hash,
		Nonce:        0,
	}
	result := mining.Mine(&newBlock, mining.ActiveDifficulty)
	if result.Hash == "" {
		return mining.MineResult{}, errors.New("mining failed: nonce space exhausted")
	}
	bc.Blocks = append(bc.Blocks, newBlock)
	bc.Pending = []transaction.Transaction{}
	return result, nil
}

// AppendBlock appends a fully-mined block received from a peer.
// It checks hash integrity, PoW prefix, and linkage to the current tip.
func (bc *Blockchain) AppendBlock(b block.Block) error {
	if b.Hash != b.CalculateHash() {
		return errors.New("block hash integrity check failed")
	}
	target := strings.Repeat("0", mining.ActiveDifficulty)
	if !strings.HasPrefix(b.Hash, target) {
		return errors.New("block does not meet proof-of-work difficulty")
	}
	tip := bc.GetLatestBlock()
	if b.PreviousHash != tip.Hash {
		return errors.New("block does not link to current chain tip")
	}
	if b.Index != tip.Index+1 {
		return errors.New("block index is not sequential")
	}
	if b.Timestamp <= tip.Timestamp {
		return errors.New("block timestamp must be greater than previous block")
	}
	bc.Blocks = append(bc.Blocks, b)
	return nil
}

// ReorgResult describes the outcome of a chain reorganization.
type ReorgResult struct {
	OrphanedBlocks      []block.Block
	RescuedTransactions []transaction.Transaction
}

// Reorganize replaces the local chain with candidate if candidate is valid and
// has greater total work (more blocks). It identifies orphaned blocks, rescues
// transactions that are no longer confirmed, and returns the result.
// Returns an error if candidate is not better or is invalid.
func (bc *Blockchain) Reorganize(candidate []block.Block) (ReorgResult, error) {
	if len(candidate) <= len(bc.Blocks) {
		return ReorgResult{}, errors.New("candidate chain does not have greater total work")
	}

	// Find the fork point — the last index where both chains share the same hash.
	forkIdx := 0
	for i := 0; i < len(bc.Blocks) && i < len(candidate); i++ {
		if bc.Blocks[i].Hash == candidate[i].Hash {
			forkIdx = i
		} else {
			break
		}
	}

	// Blocks in our chain after the fork point are now orphaned.
	orphanedBlocks := make([]block.Block, len(bc.Blocks)-forkIdx-1)
	copy(orphanedBlocks, bc.Blocks[forkIdx+1:])

	// Build a set of tx IDs already confirmed in the new chain (after fork point).
	confirmed := make(map[string]struct{})
	for _, b := range candidate[forkIdx+1:] {
		for _, tx := range b.Transactions {
			confirmed[tx.ID] = struct{}{}
		}
	}

	// Replace the chain.
	bc.Blocks = candidate

	// Rescue orphaned transactions that are still valid under the new chain state.
	var rescued []transaction.Transaction
	for _, ob := range orphanedBlocks {
		for _, tx := range ob.Transactions {
			if tx.Sender == Faucet {
				continue // never re-pool coinbase-equivalent txs
			}
			if _, done := confirmed[tx.ID]; done {
				continue // already in the new chain
			}
			if bc.AddTransaction(tx) == nil {
				rescued = append(rescued, tx)
			}
		}
	}

	return ReorgResult{
		OrphanedBlocks:      orphanedBlocks,
		RescuedTransactions: rescued,
	}, nil
}

// ReplaceChain replaces the local chain with the incoming blocks.
// Caller must ensure the incoming chain is already validated and longer.
func (bc *Blockchain) ReplaceChain(blocks []block.Block) {
	bc.Blocks = blocks
}

func (bc *Blockchain) Size() int {
	return len(bc.Blocks)
}

func (bc *Blockchain) GetBlock(index int) (block.Block, bool) {
	if index < 0 || index >= len(bc.Blocks) {
		return block.Block{}, false
	}
	return bc.Blocks[index], true
}
