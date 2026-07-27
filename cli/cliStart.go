package cli

import (
	"fmt"
	"toy-blockchain/blockchain"
	"toy-blockchain/ledger"
	"toy-blockchain/storage"
	"toy-blockchain/validation"
)

func Start(bc *blockchain.Blockchain, dataFile string, maxTxs int) {
	for {
		ShowMenu()

		choice := ReadChoice()
		fmt.Println("============================")

		switch choice {

		case 1:
			fmt.Println("\nAdd Transaction")
			if maxTxs > 0 && len(bc.Pending) >= maxTxs {
				fmt.Printf("Pending pool full (%d/%d). Mine the block first.\n", len(bc.Pending), maxTxs)
				break
			}
			tx, err := ReadTransaction()
			if err != nil {
				fmt.Println("Input error:", err)
				break
			}
			if err := bc.AddTransaction(tx); err != nil {
				fmt.Println("Transaction rejected:", err)
				break
			}
			fmt.Println("Transaction added to pending pool.")

		case 2:
			fmt.Println("\nMine Block")
			result, err := bc.MineBlock()
			if err != nil {
				fmt.Println("Mining failed:", err)
				break
			}
			fmt.Printf("Mining done! Nonce: %d | Attempts: %d | Time: %s\n", result.Nonce, result.Attempts, result.Elapsed)
			if err := storage.SaveBlockchain(bc, dataFile); err != nil {
				fmt.Println("Warning: auto-save failed:", err)
			}
			fmt.Println("Block mined and saved.")

		case 3:
			fmt.Println("\nPrint Ledger")
			ledger.PrintLedger(bc)

		case 4:
			fmt.Println("\nShow Balances")
			ledger.PrintBalances(bc)

		case 5:
			fmt.Println("\nValidate Blockchain")
			valid, idx := validation.IsValid(bc)
			if valid {
				fmt.Println("Blockchain is valid.")
			} else {
				fmt.Printf("Blockchain is INVALID at block %d.\n", idx)
			}

		case 6:
			fmt.Println("\nSave Blockchain")
			if err := storage.SaveBlockchain(bc, dataFile); err != nil {
				fmt.Println("Error saving blockchain:", err)
			} else {
				fmt.Println("Blockchain saved successfully.")
			}

		case 7:
			fmt.Println("\nExiting...")
			if err := storage.SaveBlockchain(bc, dataFile); err != nil {
				fmt.Println("Warning: could not save on exit:", err)
			}
			fmt.Println("Thank you for using Toy Blockchain!")
			return

		default:
			fmt.Println("\nInvalid choice. Please try again.")
		}
		fmt.Println()
	}
}
