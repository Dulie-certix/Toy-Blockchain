package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"toy-blockchain/block"
	"toy-blockchain/blockchain"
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
	return &blockchain.Blockchain{Blocks: blocks, Pending: []transaction.Transaction{}}, nil
}

func InitializeBlockchain(path string) *blockchain.Blockchain {
	bc, err := LoadBlockchain(path)
	if err != nil {
		if os.IsNotExist(err) {
			return blockchain.NewBlockchain()
		}
		fmt.Println("Error loading blockchain:", err)
		fmt.Println("Starting fresh chain.")
		return blockchain.NewBlockchain()
	}
	return bc
}
