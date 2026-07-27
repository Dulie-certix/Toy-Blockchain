package cli

import (
	"fmt"
)

func ShowMenu() {
	fmt.Println("============================")
	fmt.Println("       TOY BLOCKCHAIN       ")
	fmt.Println("============================")
	fmt.Println("1. Add Transaction")
	fmt.Println("2. Mine Block")
	fmt.Println("3. Print Ledger")
	fmt.Println("4. Show Balances")
	fmt.Println("5. Validate Blockchain")
	fmt.Println("6. Save Blockchain")
	fmt.Println("7. Exit")
	fmt.Println("============================")
	fmt.Print("Enter Choice: ")
}
