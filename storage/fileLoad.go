package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"toy-blockchain/block"
	"toy-blockchain/blockchain"
	"toy-blockchain/mining"
	"toy-blockchain/transaction"
)

func LoadBlockchain(path string) (*blockchain.Blockchain, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var blocks []block.Block
	if err := json.Unmarshal(data, &blocks); err != nil {
		return nil, errors.New("ledger file is corrupt: " + err.Error())
	}
	if len(blocks) > 0 && blocks[0].Difficulty > 0 {
		mining.ActiveDifficulty = blocks[0].Difficulty
	}
	return &blockchain.Blockchain{Blocks: blocks, Pending: []transaction.Transaction{}}, nil
}

// LoadMempool reads a saved mempool file and re-adds valid transactions into bc.
// Silently skips missing file or individual invalid transactions.
func LoadMempool(bc *blockchain.Blockchain, path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return // file missing is normal on first run
	}
	var txs []transaction.Transaction
	if err := json.Unmarshal(data, &txs); err != nil {
		fmt.Println("Warning: mempool file corrupt, starting with empty mempool")
		return
	}
	loaded := 0
	for _, tx := range txs {
		if bc.AddTransaction(tx) == nil {
			loaded++
		}
	}
	if loaded > 0 {
		fmt.Printf("Mempool loaded  pending=%d\n", loaded)
	}
}

func InitializeBlockchain(path string) *blockchain.Blockchain {
	bc, err := LoadBlockchain(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // caller must create fresh chain with correct settings
		}
		fmt.Println("Error loading blockchain:", err)
		fmt.Println("Starting fresh chain.")
		return nil
	}
	return bc
}
