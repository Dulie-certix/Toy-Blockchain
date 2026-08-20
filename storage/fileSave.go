package storage

import (
	"encoding/json"
	"os"

	"toy-blockchain/blockchain"
)

func SaveBlockchain(bc *blockchain.Blockchain, path string) error {
	data, err := json.MarshalIndent(bc.Blocks, "", "    ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func SaveMempool(bc *blockchain.Blockchain, path string) error {
	data, err := json.MarshalIndent(bc.PendingSnapshot(), "", "    ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
