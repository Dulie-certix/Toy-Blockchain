package transaction

import (
	"crypto/rand"
	"encoding/hex"
)

type Transaction struct {
	ID        string
	Sender    string
	Recipient string
	Amount    int64
}

func NewTransaction(sender, recipient string, amount int64) Transaction {
	id := make([]byte, 16)
	rand.Read(id)
	return Transaction{
		ID:        hex.EncodeToString(id),
		Sender:    sender,
		Recipient: recipient,
		Amount:    amount,
	}
}

func (t Transaction) IsValid() bool {
	return t.Sender != "" &&
		t.Recipient != "" &&
		t.Amount > 0
}
