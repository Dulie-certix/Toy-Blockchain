package main

import (
	"fmt"
	"toy-blockchain/blockchain"
	"toy-blockchain/mining"
	"toy-blockchain/storage"
	"toy-blockchain/transaction"
)

func mine(bc *blockchain.Blockchain) {
	result, err := bc.MineBlock()
	if err != nil {
		fmt.Println("  Mine error:", err)
		return
	}
	fmt.Printf("  Block %d mined — nonce: %d | attempts: %d | time: %s\n",
		bc.Size()-1, result.Nonce, result.Attempts, result.Elapsed)
}

func add(bc *blockchain.Blockchain, sender, recipient string, amount int64) {
	tx := transaction.NewTransaction(sender, recipient, amount)
	if err := bc.AddTransaction(tx); err != nil {
		fmt.Printf("  TX rejected (%s -> %s : %d): %v\n", sender, recipient, amount, err)
	} else {
		fmt.Printf("  TX added: %s -> %s : %d\n", sender, recipient, amount)
	}
}

func main() {
	mining.ActiveDifficulty = 3
	bc := blockchain.NewBlockchain()

	fmt.Println("=== Seeding blockchain ===")

	// Block 1 — fund initial accounts via FAUCET
	fmt.Println("\nBlock 1: Fund accounts")
	add(bc, "FAUCET", "Alice", 1000)
	add(bc, "FAUCET", "Bob", 500)
	add(bc, "FAUCET", "Carol", 300)
	add(bc, "FAUCET", "Dave", 200)
	mine(bc)

	// Block 2 — Alice and Bob send to others
	fmt.Println("\nBlock 2: Alice and Bob transact")
	add(bc, "Alice", "Bob", 200)
	add(bc, "Alice", "Carol", 150)
	add(bc, "Bob", "Dave", 100)
	mine(bc)

	// Block 3 — Carol and Dave send back
	fmt.Println("\nBlock 3: Carol and Dave transact")
	add(bc, "Carol", "Alice", 80)
	add(bc, "Dave", "Bob", 50)
	add(bc, "Carol", "Dave", 30)
	mine(bc)

	// Block 4 — new user Eve introduced
	fmt.Println("\nBlock 4: Eve joins")
	add(bc, "FAUCET", "Eve", 200)
	add(bc, "Alice", "Eve", 100)
	add(bc, "Bob", "Alice", 60)
	mine(bc)

	// Block 5 — Eve transacts after funded
	fmt.Println("\nBlock 5: Eve transacts")
	add(bc, "Eve", "Carol", 90)
	add(bc, "Dave", "Alice", 40)
	add(bc, "Carol", "Bob", 70)
	mine(bc)

	// Block 6 — final settlements
	fmt.Println("\nBlock 6: Final settlements")
	add(bc, "Alice", "Dave", 55)
	add(bc, "Bob", "Eve", 30)
	add(bc, "Carol", "Dave", 20)
	mine(bc)

	if err := storage.SaveBlockchain(bc, "ledger.json"); err != nil {
		fmt.Println("Save error:", err)
		return
	}

	fmt.Printf("\n=== Done — %d blocks saved to ledger.json ===\n", bc.Size())
	fmt.Println("\nFinal balances:")
	for _, u := range []string{"Alice", "Bob", "Carol", "Dave", "Eve"} {
		fmt.Printf("  %-8s : %d\n", u, bc.GetBalance(u))
	}
}
