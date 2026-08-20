package cli

import "fmt"

func ShowMenu() {
	fmt.Println("══════════════════════════════")
	fmt.Println("       TOY BLOCKCHAIN         ")
	fmt.Println("══════════════════════════════")
	fmt.Println("  💼  1. Wallets    ►         ")
	fmt.Println("══════════════════════════════")
	fmt.Println("    💸 TRANSACTIONS           ")
	fmt.Println("   2. Send Transaction        ")
	fmt.Println("   3. Show Pending (Mempool)  ")
	fmt.Println("══════════════════════════════")
	fmt.Println("    ⛏  MINING & LEDGER       ")
	fmt.Println("   4. Mine Block              ")
	fmt.Println("   5. Print Ledger            ")
	fmt.Println("   6. Validate Blockchain     ")
	fmt.Println("   7. Show Block by Index     ")
	fmt.Println("   8. Show Block Count        ")
	fmt.Println("══════════════════════════════")
	fmt.Println("  🌐  9. Network   ►          ")
	fmt.Println("══════════════════════════════")
	fmt.Println("  10. Save Blockchain         ")
	fmt.Println("  11. Exit                    ")
	fmt.Println("══════════════════════════════")
	fmt.Print("Enter Choice: ")
}

func ShowWalletMenu() {
	fmt.Println("══════════════════════════════")
	fmt.Println("       💼 WALLETS             ")
	fmt.Println("══════════════════════════════")
	fmt.Println("   1. Create Wallet           ")
	fmt.Println("   2. List Wallets            ")
	fmt.Println("   3. Show Wallet Balance     ")
	fmt.Println("══════════════════════════════")
	fmt.Println("   0. Back                    ")
	fmt.Println("══════════════════════════════")
	fmt.Print("Enter Choice: ")
}

func ShowNetworkMenu() {
	fmt.Println("══════════════════════════════")
	fmt.Println("       🌐 NETWORK             ")
	fmt.Println("══════════════════════════════")
	fmt.Println("   1. List Peers              ")
	fmt.Println("   2. Add Peer                ")
	fmt.Println("   3. Remove Peer             ")
	fmt.Println("   4. Sync from Peer          ")
	fmt.Println("   5. Show Forks              ")
	fmt.Println("══════════════════════════════")
	fmt.Println("   0. Back                   ")
	fmt.Println("══════════════════════════════")
	fmt.Print("Enter Choice: ")
}
