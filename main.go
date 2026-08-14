package main

import (
	"flag"
	"fmt"
	"toy-blockchain/cli"
	"toy-blockchain/mining"
	"toy-blockchain/node"
	"toy-blockchain/storage"
)

func main() {
	difficulty := flag.Int("difficulty", mining.Difficulty, "proof-of-work difficulty (leading zero hex digits)")
	dataFile := flag.String("data-file", "ledger.json", "path to the chain data file")
	maxTxs := flag.Int("max-txs", 0, "max transactions per block (0 = unlimited)")
	httpPort := flag.String("http-port", "", "HTTP API port, e.g. 8080 (disabled if empty)")
	flag.Parse()

	mining.ActiveDifficulty = *difficulty

	fmt.Println()
	fmt.Printf("Toy Blockchain Started (difficulty=%d, data-file=%s)\n", mining.ActiveDifficulty, *dataFile)

	bc := storage.InitializeBlockchain(*dataFile)

	if *httpPort != "" {
		kp, err := node.InitializeKeyPair("identity.json")
		if err != nil {
			fmt.Println("Failed to initialize key pair:", err)
			return
		}
		addr := ":" + *httpPort
		peers := node.NewPeerSet(addr)
		srv := node.NewServer(bc, kp, peers)
		fmt.Printf("HTTP API listening on %s\n", addr)
		go func() {
			if err := srv.Start(addr); err != nil {
				fmt.Println("HTTP server error:", err)
			}
		}()
	}

	cli.Start(bc, *dataFile, *maxTxs)
}
