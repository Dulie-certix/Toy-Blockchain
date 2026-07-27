package cli

import (
	"fmt"
	"toy-blockchain/blockchain"
	"toy-blockchain/ledger"
	"toy-blockchain/mining"
	"toy-blockchain/storage"
	"toy-blockchain/validation"
)

func Start(bc *blockchain.Blockchain, dataFile string, maxTxs int) {
	df := &dataFile
	mt := &maxTxs
	for {
		ShowMenu()

		choice := ReadChoice()
		fmt.Println("============================")

		switch choice {

		case 1:
			fmt.Println("\nAdd Transaction")
			if maxTxs > 0 && len(bc.Pending) >= *mt {
				fmt.Printf("Pending pool full (%d/%d). Mine the block first.\n", len(bc.Pending), *mt)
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
			if err := storage.SaveBlockchain(bc, *df); err != nil {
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
			if err := storage.SaveBlockchain(bc, *df); err != nil {
				fmt.Println("Error saving blockchain:", err)
			} else {
				fmt.Println("Blockchain saved successfully.")
			}

		case 7:
			fmt.Println("\nShow Pending Transactions")
			if len(bc.Pending) == 0 {
				fmt.Println("No pending transactions.")
			} else {
				fmt.Printf("Pending transactions (%d):\n", len(bc.Pending))
				for i, tx := range bc.Pending {
					fmt.Printf("  [%d] %s -> %s : %d\n", i+1, tx.Sender, tx.Recipient, tx.Amount)
				}
			}

		case 8:
			fmt.Println("\nShow Block by Index")
			fmt.Print("Block index: ")
			var idx int
			if _, err := fmt.Scan(&idx); err != nil {
				fmt.Println("Invalid index.")
				break
			}
			b, ok := bc.GetBlock(idx)
			if !ok {
				fmt.Printf("Block %d not found. Chain has %d blocks (0-%d).\n", idx, bc.Size(), bc.Size()-1)
				break
			}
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
			fmt.Println("--------------------------------------")

		case 9:
			fmt.Println("\nShow Block Count")
			fmt.Printf("Total blocks in chain: %d\n", bc.Size())

		case 10:
			showConfigMenu(df, mt)

		case 11:
			fmt.Println("\nExiting...")
			if err := storage.SaveBlockchain(bc, *df); err != nil {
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

func showConfigMenu(dataFile *string, maxTxs *int) {
	for {
		fmt.Println("\n====== CONFIGURE SETTINGS ======")
		fmt.Printf("  1. Set Difficulty       (current: %d)\n", mining.ActiveDifficulty)
		fmt.Printf("  2. Set Max Txs Per Block (current: %d)\n", *maxTxs)
		fmt.Printf("  3. Set Data File Path    (current: %s)\n", *dataFile)
		fmt.Println("  4. Back to Main Menu")
		fmt.Println("================================")
		fmt.Print("Enter Choice: ")

		choice := ReadChoice()
		fmt.Println("================================")

		switch choice {
		case 1:
			fmt.Print("New difficulty (1-6): ")
			var d int
			if _, err := fmt.Scan(&d); err != nil || d < 1 || d > 6 {
				fmt.Println("Invalid difficulty. Must be between 1 and 6.")
				break
			}
			mining.ActiveDifficulty = d
			fmt.Printf("Difficulty set to %d.\n", d)

		case 2:
			fmt.Print("New max txs per block (0 = unlimited): ")
			var m int
			if _, err := fmt.Scan(&m); err != nil || m < 0 {
				fmt.Println("Invalid value. Must be 0 or greater.")
				break
			}
			*maxTxs = m
			fmt.Printf("Max txs per block set to %d.\n", m)

		case 3:
			fmt.Print("New data file path: ")
			var path string
			if _, err := fmt.Scan(&path); err != nil || path == "" {
				fmt.Println("Invalid path.")
				break
			}
			*dataFile = path
			fmt.Printf("Data file path set to %s.\n", path)

		case 4:
			return

		default:
			fmt.Println("Invalid choice.")
		}
	}
}
