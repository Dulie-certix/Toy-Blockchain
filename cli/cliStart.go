package cli

import (
	"fmt"
	"toy-blockchain/blockchain"
	"toy-blockchain/ledger"
	"toy-blockchain/node"
	"toy-blockchain/storage"
	"toy-blockchain/transaction"
	"toy-blockchain/validation"
	"toy-blockchain/wallet"
)

func Start(bc *blockchain.Blockchain, dataFile string, ws *wallet.WalletStore, srv *node.Server, noCLI bool) {
	// In headless/Docker mode, block forever — the HTTP server runs in a goroutine.
	if noCLI {
		select {}
	}
	df := &dataFile

	for {
		ShowMenu()
		choice := ReadChoice()
		fmt.Println("============================")

		switch choice {

		case 1:
			showWalletMenu(bc, ws)

		case 2:
			fmt.Println("\nSend Transaction")
			fmt.Print("Sender (wallet name, or FAUCET): ")
			sender := readLine()
			fmt.Print("Recipient (wallet name): ")
			recipient := readLine()
			fmt.Print("Amount: ")
			var amount int64
			if _, err := fmt.Scan(&amount); err != nil || amount <= 0 {
				fmt.Println("Invalid amount.")
				break
			}
			readNewline()

			tx := transaction.NewTransaction(sender, recipient, amount)

			if sender != blockchain.Faucet {
				w, err := ws.Get(sender)
				if err != nil {
					fmt.Printf("Wallet '%s' not found. Create it first (option 1).\n", sender)
					break
				}
				tx.Sign(w.PrivateKey)
				fmt.Printf("Transaction signed with %s's private key.\n", sender)
			}

			if err := bc.AddTransaction(tx); err != nil {
				fmt.Println("Transaction rejected:", err)
				break
			}
			fmt.Printf("Transaction added to mempool.\n  ID: %s\n  %s -> %s : %d\n", tx.ID, sender, recipient, amount)

		case 3:
			fmt.Println("\nPending Transactions (Mempool)")
			snap := bc.PendingSnapshot()
			if len(snap) == 0 {
				fmt.Println("Mempool is empty.")
				break
			}
			fmt.Printf("%-36s  %-20s  %-20s  %s\n", "TX ID", "SENDER", "RECIPIENT", "AMOUNT")
			fmt.Println("-------------------------------------------------------------------------------------")
			for _, tx := range snap {
				fmt.Printf("%-36s  %-20s  %-20s  %d\n", tx.ID, tx.Sender, tx.Recipient, tx.Amount)
			}

		case 4:
			fmt.Println("\nMine Block")
			result, err := bc.MineBlock()
			if err != nil {
				fmt.Println("Mining failed:", err)
				break
			}
			fmt.Printf("Block mined!  Nonce: %d | Attempts: %d | Time: %s\n",
				result.Nonce, result.Attempts, result.Elapsed)
			if err := storage.SaveBlockchain(bc, *df); err != nil {
				fmt.Println("Warning: auto-save failed:", err)
			}
			if srv != nil {
				srv.BroadcastLatestBlock()
			}

		case 5:
			fmt.Println("\nPrint Ledger")
			ledger.PrintLedger(bc)

		case 6:
			fmt.Println("\nValidate Blockchain")
			valid, idx := validation.IsValid(bc)
			if valid {
				fmt.Println("Blockchain is valid.")
			} else {
				fmt.Printf("Blockchain INVALID at block %d.\n", idx)
			}

		case 7:
			fmt.Println("\nShow Block by Index")
			fmt.Print("Block index: ")
			var idx int
			if _, err := fmt.Scan(&idx); err != nil {
				fmt.Println("Invalid index.")
				readNewline()
				break
			}
			readNewline()
			b, ok := bc.GetBlock(idx)
			if !ok {
				fmt.Printf("Block %d not found (chain has %d blocks).\n", idx, bc.Size())
				break
			}
			fmt.Println("--------------------------------------")
			fmt.Println("Index       :", b.Index)
			fmt.Println("Timestamp   :", b.Timestamp)
			fmt.Println("PrevHash    :", b.PreviousHash)
			fmt.Println("Hash        :", b.Hash)
			fmt.Println("Nonce       :", b.Nonce)
			fmt.Printf("Transactions: %d\n", len(b.Transactions))
			for _, tx := range b.Transactions {
				fmt.Printf("  %s -> %s : %d  [%s]\n", tx.Sender, tx.Recipient, tx.Amount, tx.ID[:8]+"...")
			}
			fmt.Println("--------------------------------------")

		case 8:
			fmt.Printf("\nTotal blocks in chain: %d\n", bc.Size())

		case 9:
			showNetworkMenu(srv)

		case 10:
			fmt.Println("\nSave Blockchain")
			if err := storage.SaveBlockchain(bc, *df); err != nil {
				fmt.Println("Error:", err)
			} else {
				fmt.Println("Saved.")
			}

		case 11:
			fmt.Println("\nExiting...")
			if err := storage.SaveBlockchain(bc, *df); err != nil {
				fmt.Println("Warning: could not save on exit:", err)
			}
			fmt.Println("Goodbye!")
			return

		default:
			fmt.Println("Invalid choice.")
		}
		fmt.Println()
	}
}

func showWalletMenu(bc *blockchain.Blockchain, ws *wallet.WalletStore) {
	for {
		ShowWalletMenu()
		switch ReadChoice() {
		case 1:
			fmt.Println("\nCreate Wallet")
			fmt.Print("Wallet name: ")
			name := readLine()
			if name == "" {
				fmt.Println("Name cannot be empty.")
				break
			}
			w, err := ws.Create(name)
			if err != nil {
				fmt.Println("Error:", err)
				break
			}
			fmt.Printf("Wallet created!\n  Name      : %s\n  Public Key: %s\n", w.Name, w.PublicKeyHex())
		case 2:
			fmt.Println("\nList Wallets")
			names := ws.List()
			if len(names) == 0 {
				fmt.Println("No wallets found. Create one with option 1.")
				break
			}
			fmt.Printf("%-20s  %-64s  %s\n", "NAME", "PUBLIC KEY", "BALANCE")
			fmt.Println("----------------------------------------------------------------------------------------------------")
			for _, name := range names {
				w, _ := ws.Get(name)
				bal := bc.GetBalance(name)
				fmt.Printf("%-20s  %-64s  %d\n", name, w.PublicKeyHex(), bal)
			}
		case 3:
			fmt.Println("\nShow Wallet Balance")
			fmt.Print("Wallet name: ")
			name := readLine()
			bal := bc.GetBalance(name)
			fmt.Printf("Balance of %s: %d\n", name, bal)
		case 0:
			return
		default:
			fmt.Println("Invalid choice.")
		}
		fmt.Println()
	}
}

func showNetworkMenu(srv *node.Server) {
	for {
		ShowNetworkMenu()
		switch ReadChoice() {
		case 1:
			fmt.Println("\nList Peers")
			if srv == nil {
				fmt.Println("HTTP node not running. Use --http-port to enable.")
				break
			}
			peers := srv.ListPeers()
			if len(peers) == 0 {
				fmt.Println("No peers connected.")
			} else {
				for i, p := range peers {
					fmt.Printf("  [%d] %s\n", i+1, p)
				}
			}
		case 2:
			fmt.Println("\nAdd Peer")
			if srv == nil {
				fmt.Println("HTTP node not running.")
				break
			}
			fmt.Print("Peer address (host:port or port): ")
			addr := normalizeAddr(readLine())
			if err := srv.AddPeer(addr); err != nil {
				fmt.Println("Error:", err)
			} else {
				fmt.Printf("Peer %s added.\n", addr)
			}
		case 3:
			fmt.Println("\nRemove Peer")
			if srv == nil {
				fmt.Println("HTTP node not running.")
				break
			}
			fmt.Print("Peer address (host:port or port): ")
			addr := normalizeAddr(readLine())
			srv.RemovePeer(addr)
			fmt.Printf("Peer %s removed.\n", addr)
		case 4:
			fmt.Println("\nSync from Peer")
			if srv == nil {
				fmt.Println("HTTP node not running.")
				break
			}
			fmt.Print("Peer address (host:port or port): ")
			addr := normalizeAddr(readLine())
			status, blocks, err := srv.SyncFrom(addr)
			if err != nil {
				fmt.Println("Sync failed:", err)
			} else if status == "already up to date" {
				fmt.Println("Already up to date.")
			} else {
				fmt.Printf("Synced. Chain now has %d blocks.\n", blocks)
			}
		case 5:
			fmt.Println("\nShow Forks")
			if srv == nil {
				fmt.Println("HTTP node not running.")
				break
			}
			forks := srv.ListForks()
			if len(forks) == 0 {
				fmt.Println("No forks detected.")
			} else {
				for i, f := range forks {
					fmt.Printf("  [%d] Height:%d  Local:%s...  Incoming:%s...\n",
						i+1, f.Height, f.LocalHash[:8], f.IncomingHash[:8])
				}
			}
		case 0:
			return
		default:
			fmt.Println("Invalid choice.")
		}
		fmt.Println()
	}
}
