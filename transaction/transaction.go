package transaction

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
)

type Transaction struct {
	ID        string
	Sender    string
	Recipient string
	Amount    int64
	PublicKey string
	Signature string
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

func (t Transaction) signableBytes() []byte {
	type signable struct {
		ID        string
		Sender    string
		Recipient string
		Amount    int64
	}
	data, _ := json.Marshal(signable{t.ID, t.Sender, t.Recipient, t.Amount})
	return data
}

func (t *Transaction) Sign(priv ed25519.PrivateKey) {
	sig := ed25519.Sign(priv, t.signableBytes())
	t.Signature = hex.EncodeToString(sig)
	t.PublicKey = hex.EncodeToString(priv.Public().(ed25519.PublicKey))
}

func (t Transaction) Verify() bool {
	pub, err := hex.DecodeString(t.PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return false
	}
	sig, err := hex.DecodeString(t.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(pub, t.signableBytes(), sig)
}
