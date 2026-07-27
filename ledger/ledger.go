package ledger

import (
	"fmt"
	"toy-blockchain/blockchain"
)

// Balances replays the chain and returns a map of user -> balance.
func Balances(bc *blockchain.Blockchain) map[string]int64 {
	balances := make(map[string]int64)
	for _, b := range bc.Blocks {
		for _, tx := range b.Transactions {
			if tx.Sender != blockchain.Faucet {
				balances[tx.Sender] -= tx.Amount
			}
			balances[tx.Recipient] += tx.Amount
		}
	}
	return balances
}

func PrintLedger(bc *blockchain.Blockchain) {
	fmt.Println("\n========== BLOCKCHAIN LEDGER ==========")
	for _, b := range bc.Blocks {
		fmt.Println("--------------------------------------")
		fmt.Println("Block Index :", b.Index)
		fmt.Println("Timestamp   :", b.Timestamp)
		fmt.Println("PreviousHash:", b.PreviousHash)
		fmt.Println("Hash        :", b.Hash)
		fmt.Println("Nonce       :", b.Nonce)
		fmt.Println("Transactions:")
		if len(b.Transactions) == 0 {
			fmt.Println("  No Transactions")
		} else {
			for _, tx := range b.Transactions {
				fmt.Printf("  %s -> %s : %d\n", tx.Sender, tx.Recipient, tx.Amount)
			}
		}
	}
	fmt.Println("==========================================")
}

func PrintBalances(bc *blockchain.Blockchain) {
	fmt.Println("\n========== BALANCES ==========")
	for user, bal := range Balances(bc) {
		fmt.Printf("  %-15s : %d\n", user, bal)
	}
	fmt.Println("==============================")
}
