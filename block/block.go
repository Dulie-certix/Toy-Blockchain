package block

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"toy-blockchain/transaction"
)

const GenesisTimestamp int64 = 1700000000
const GenesisPrevHash = "0000000000000000000000000000000000000000000000000000000000000000"

type Block struct {
	Index           int
	Timestamp       int64
	Transactions    []transaction.Transaction
	PreviousHash    string
	Nonce           int
	Hash            string
	Difficulty      int
	MaxTransactions int
}

// Create a Root of the block
func NewGenesisBlock(difficulty, maxTransactions int) Block {
	block := Block{
		Index:           0,
		Timestamp:       GenesisTimestamp,
		Transactions:    []transaction.Transaction{},
		PreviousHash:    GenesisPrevHash,
		Nonce:           0,
		Difficulty:      difficulty,
		MaxTransactions: maxTransactions,
	}
	block.Hash = block.CalculateHash()
	return block
}

// function for struct
func (b *Block) CalculateHash() string {
	type hashInput struct {
		Index           int
		Timestamp       int64
		Transactions    []transaction.Transaction
		PreviousHash    string
		Nonce           int
		Difficulty      int
		MaxTransactions int
	}
	data, _ := json.Marshal(hashInput{
		Index:           b.Index,
		Timestamp:       b.Timestamp,
		Transactions:    b.Transactions,
		PreviousHash:    b.PreviousHash,
		Nonce:           b.Nonce,
		Difficulty:      b.Difficulty,
		MaxTransactions: b.MaxTransactions,
	})
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:])
}
