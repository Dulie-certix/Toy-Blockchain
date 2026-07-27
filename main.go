package main

import (
	"flag"
	"fmt"
	"toy-blockchain/cli"
	"toy-blockchain/mining"
	"toy-blockchain/storage"
)

func main() {
	difficulty := flag.Int("difficulty", mining.Difficulty, "proof-of-work difficulty (leading zero hex digits)")
	dataFile := flag.String("data-file", "ledger.json", "path to the chain data file")
	maxTxs := flag.Int("max-txs", 0, "max transactions per block (0 = unlimited)")
	flag.Parse()

	mining.ActiveDifficulty = *difficulty

	fmt.Println()
	fmt.Printf("Toy Blockchain Started (difficulty=%d, data-file=%s)\n", mining.ActiveDifficulty, *dataFile)

	bc := storage.InitializeBlockchain(*dataFile)
	cli.Start(bc, *dataFile, *maxTxs)
}
