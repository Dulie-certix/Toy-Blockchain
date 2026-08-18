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
