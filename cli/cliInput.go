package cli

import (
	"fmt"
	"toy-blockchain/transaction"
)

func ReadChoice() int {
	var choice int
	if _, err := fmt.Scan(&choice); err != nil {
		return -1
	}
	return choice
}

func ReadTransaction() (transaction.Transaction, error) {
	var sender, recipient string
	var amount int64

	fmt.Print("Sender: ")
	if _, err := fmt.Scan(&sender); err != nil {
		return transaction.Transaction{}, fmt.Errorf("invalid sender: %w", err)
	}
	fmt.Print("Recipient: ")
	if _, err := fmt.Scan(&recipient); err != nil {
		return transaction.Transaction{}, fmt.Errorf("invalid recipient: %w", err)
	}
	fmt.Print("Amount: ")
	if _, err := fmt.Scan(&amount); err != nil {
		return transaction.Transaction{}, fmt.Errorf("invalid amount: %w", err)
	}
	return transaction.NewTransaction(sender, recipient, amount), nil
}
