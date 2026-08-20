package blockchain

import (
	"errors"
	"math/big"
	"strings"
	"sync"
	"time"
	"toy-blockchain/block"
	"toy-blockchain/mining"
	"toy-blockchain/transaction"
)

const Faucet = "FAUCET"

type Blockchain struct {
	mu      sync.RWMutex
	Blocks  []block.Block
	Pending []transaction.Transaction
}

// TotalWork returns the cumulative proof-of-work for a chain as a *big.Int.
// Each block contributes 2^difficulty to the total, which is the expected
// number of hashes needed to find a valid nonce at that difficulty.
func TotalWork(blocks []block.Block) *big.Int {
	total := new(big.Int)
	for _, b := range blocks {
		if b.Index == 0 {
			continue // genesis contributes no work
		}
		blockWork := new(big.Int).Lsh(big.NewInt(1), uint(b.Difficulty))
		total.Add(total, blockWork)
	}
	return total
}

// ChainWork returns the total work of this blockchain's current chain.
func (bc *Blockchain) ChainWork() *big.Int {
	bc.mu.RLock()
	defer bc.mu.RUnlock()
	return TotalWork(bc.Blocks)
}

// nextDifficulty computes the difficulty for the next block.
// Called under at least a read lock.
func nextDifficulty(blocks []block.Block) int {
	current := blocks[0].Difficulty
	n := len(blocks)
	if n < 2 || (n-1)%mining.RetargetInterval != 0 {
		return current
	}
	// Window: from block (n-1-RetargetInterval) to block (n-1).
	windowStart := blocks[n-1-mining.RetargetInterval].Timestamp
	windowEnd := blocks[n-1].Timestamp
	newDiff := mining.Retarget(windowStart, windowEnd, current)
	if newDiff != current {
		return newDiff
	}
	return current
}

// Create a Blockchain
func NewBlockchain(difficulty, maxTransactions int) *Blockchain {
	genesis := block.NewGenesisBlock(difficulty, maxTransactions)
	return &Blockchain{
		Blocks:  []block.Block{genesis},
		Pending: []transaction.Transaction{},
	}
}

// GetLatestBlock returns a copy of the tip block.
func (bc *Blockchain) GetLatestBlock() block.Block {
	bc.mu.RLock()
	defer bc.mu.RUnlock()
	return bc.Blocks[len(bc.Blocks)-1]
}

// GetBalance replays the chain to compute balance for a user.
func (bc *Blockchain) GetBalance(user string) int64 {
	bc.mu.RLock()
	defer bc.mu.RUnlock()
	return bc.getBalanceLocked(user)
}

// getBalanceLocked computes balance without acquiring the lock.
// Caller must hold at least bc.mu.RLock.
func (bc *Blockchain) getBalanceLocked(user string) int64 {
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
		bc.mu.RLock()
		bal := bc.getBalanceLocked(tx.Sender)
		bc.mu.RUnlock()
		if bal < tx.Amount {
			return errors.New("insufficient balance")
		}
	}
	bc.mu.Lock()
	defer bc.mu.Unlock()
	for _, p := range bc.Pending {
		if p.ID == tx.ID {
			return errors.New("duplicate transaction")
		}
	}
	bc.Pending = append(bc.Pending, tx)
	return nil
}

// PendingCount returns the number of pending transactions.
func (bc *Blockchain) PendingCount() int {
	bc.mu.RLock()
	defer bc.mu.RUnlock()
	return len(bc.Pending)
}

// PendingSnapshot returns a copy of the pending transaction pool.
func (bc *Blockchain) PendingSnapshot() []transaction.Transaction {
	bc.mu.RLock()
	defer bc.mu.RUnlock()
	out := make([]transaction.Transaction, len(bc.Pending))
	copy(out, bc.Pending)
	return out
}

// BlocksCopy returns a deep copy of the chain suitable for serialisation.
func (bc *Blockchain) BlocksCopy() []block.Block {
	bc.mu.RLock()
	defer bc.mu.RUnlock()
	out := make([]block.Block, len(bc.Blocks))
	copy(out, bc.Blocks)
	return out
}

// MineBlock prepares a candidate block under the read lock, mines it without
// holding any lock, then commits the result under the write lock.
func (bc *Blockchain) MineBlock() (mining.MineResult, error) {
	// --- snapshot pending + tip under read lock ---
	bc.mu.RLock()
	if len(bc.Pending) == 0 {
		bc.mu.RUnlock()
		return mining.MineResult{}, errors.New("no pending transactions to mine")
	}
	latest := bc.Blocks[len(bc.Blocks)-1]
	genesis := bc.Blocks[0]
	maxTx := genesis.MaxTransactions
	batch := bc.Pending
	if maxTx > 0 && len(batch) > maxTx {
		batch = batch[:maxTx]
	}
	pendingSnap := make([]transaction.Transaction, len(batch))
	copy(pendingSnap, batch)
	bc.mu.RUnlock()

	// --- mine without holding any lock ---
	newDiff := genesis.Difficulty
	{
		// Snapshot blocks for retarget calculation (no lock needed — we already
		// have a consistent snapshot from the read-lock phase above).
		bc.mu.RLock()
		newDiff = nextDifficulty(bc.Blocks)
		bc.mu.RUnlock()
	}
	newBlock := block.Block{
		Index:           latest.Index + 1,
		Timestamp:       time.Now().Unix(),
		Transactions:    pendingSnap,
		PreviousHash:    latest.Hash,
		Nonce:           0,
		Difficulty:      newDiff,
		MaxTransactions: genesis.MaxTransactions,
	}
	result := mining.Mine(&newBlock, newDiff)
	if result.Hash == "" {
		return mining.MineResult{}, errors.New("mining failed: nonce space exhausted")
	}

	// --- commit under write lock ---
	bc.mu.Lock()
	// Re-check tip hasn't changed while we were mining.
	currentTip := bc.Blocks[len(bc.Blocks)-1]
	if newBlock.PreviousHash != currentTip.Hash {
		bc.mu.Unlock()
		return mining.MineResult{}, errors.New("chain tip changed during mining; retry")
	}
	bc.Blocks = append(bc.Blocks, newBlock)
	// Remove only the mined txs from the pending pool.
	minedIDs := make(map[string]struct{}, len(newBlock.Transactions))
	for _, tx := range newBlock.Transactions {
		minedIDs[tx.ID] = struct{}{}
	}
	filtered := bc.Pending[:0]
	for _, tx := range bc.Pending {
		if _, done := minedIDs[tx.ID]; !done {
			filtered = append(filtered, tx)
		}
	}
	bc.Pending = filtered
	bc.mu.Unlock()
	return result, nil
}

// AppendBlock appends a fully-mined block received from a peer.
// It checks hash integrity, PoW prefix, and linkage to the current tip.
func (bc *Blockchain) AppendBlock(b block.Block) error {
	if b.Hash != b.CalculateHash() {
		return errors.New("block hash integrity check failed")
	}
	bc.mu.Lock()
	defer bc.mu.Unlock()
	genesis := bc.Blocks[0]
	target := strings.Repeat("0", b.Difficulty)
	if !strings.HasPrefix(b.Hash, target) {
		return errors.New("block does not meet proof-of-work difficulty")
	}
	// Difficulty must match what the chain expects for this height.
	expectedDiff := nextDifficulty(bc.Blocks)
	if b.Difficulty != expectedDiff {
		return errors.New("block difficulty does not match expected difficulty")
	}
	if b.MaxTransactions != genesis.MaxTransactions {
		return errors.New("block max-transactions does not match chain")
	}
	tip := bc.Blocks[len(bc.Blocks)-1]
	if b.PreviousHash != tip.Hash {
		return errors.New("block does not link to current chain tip")
	}
	if b.Index != tip.Index+1 {
		return errors.New("block index is not sequential")
	}
	if b.Timestamp <= tip.Timestamp {
		return errors.New("block timestamp must be greater than previous block")
	}
	if genesis.MaxTransactions > 0 && len(b.Transactions) > genesis.MaxTransactions {
		return errors.New("block exceeds max transactions")
	}
	bc.Blocks = append(bc.Blocks, b)
	// Remove txs confirmed in this block from the pending pool.
	confirmed := make(map[string]struct{}, len(b.Transactions))
	for _, tx := range b.Transactions {
		confirmed[tx.ID] = struct{}{}
	}
	filtered := bc.Pending[:0]
	for _, tx := range bc.Pending {
		if _, done := confirmed[tx.ID]; !done {
			filtered = append(filtered, tx)
		}
	}
	bc.Pending = filtered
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
	bc.mu.Lock()
	defer bc.mu.Unlock()

	if len(candidate) <= len(bc.Blocks) {
		return ReorgResult{}, errors.New("candidate chain does not have greater total work")
	}
	// Use cumulative work instead of block count.
	if TotalWork(candidate).Cmp(TotalWork(bc.Blocks)) <= 0 {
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
	// Use the locked variant to avoid re-acquiring the mutex.
	var rescued []transaction.Transaction
	for _, ob := range orphanedBlocks {
		for _, tx := range ob.Transactions {
			if tx.Sender == Faucet {
				continue
			}
			if _, done := confirmed[tx.ID]; done {
				continue
			}
			if bc.addTransactionLocked(tx) == nil {
				rescued = append(rescued, tx)
			}
		}
	}

	return ReorgResult{
		OrphanedBlocks:      orphanedBlocks,
		RescuedTransactions: rescued,
	}, nil
}

// addTransactionLocked is AddTransaction without lock acquisition.
// Caller must hold bc.mu.Lock.
func (bc *Blockchain) addTransactionLocked(tx transaction.Transaction) error {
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
		if bc.getBalanceLocked(tx.Sender) < tx.Amount {
			return errors.New("insufficient balance")
		}
	}
	for _, p := range bc.Pending {
		if p.ID == tx.ID {
			return errors.New("duplicate transaction")
		}
	}
	bc.Pending = append(bc.Pending, tx)
	return nil
}

// ReplaceChain replaces the local chain with the incoming blocks and removes
// any pending txs that are already confirmed in the new chain.
func (bc *Blockchain) ReplaceChain(blocks []block.Block) {
	bc.mu.Lock()
	defer bc.mu.Unlock()
	confirmed := make(map[string]struct{})
	for _, b := range blocks {
		for _, tx := range b.Transactions {
			confirmed[tx.ID] = struct{}{}
		}
	}
	filtered := bc.Pending[:0]
	for _, tx := range bc.Pending {
		if _, done := confirmed[tx.ID]; !done {
			filtered = append(filtered, tx)
		}
	}
	bc.Pending = filtered
	bc.Blocks = blocks
}

func (bc *Blockchain) Size() int {
	bc.mu.RLock()
	defer bc.mu.RUnlock()
	return len(bc.Blocks)
}

func (bc *Blockchain) GetBlock(index int) (block.Block, bool) {
	bc.mu.RLock()
	defer bc.mu.RUnlock()
	if index < 0 || index >= len(bc.Blocks) {
		return block.Block{}, false
	}
	return bc.Blocks[index], true
}

// SetBlocks directly sets the chain without locking.
// Use only when constructing a temporary Blockchain for validation purposes.
func (bc *Blockchain) SetBlocks(blocks []block.Block) {
	bc.Blocks = blocks
}
