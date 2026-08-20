package tests

import (
	"strings"
	"testing"
	"time"
	"toy-blockchain/block"
	"toy-blockchain/blockchain"
	"toy-blockchain/mining"
	"toy-blockchain/node"
	"toy-blockchain/transaction"
	"toy-blockchain/validation"
)

func signedTx(sender, recipient string, amount int64) transaction.Transaction {
	kp, _ := node.GenerateKeyPair()
	tx := transaction.NewTransaction(sender, recipient, amount)
	tx.Sign(kp.PrivateKey)
	return tx
}

// 1. Hash determinism — same block always produces same hash
func TestHashDeterminism(t *testing.T) {
	b := block.Block{
		Index:        1,
		Timestamp:    1700000001,
		Transactions: []transaction.Transaction{},
		PreviousHash: "abc123",
		Nonce:        42,
	}
	h1 := b.CalculateHash()
	h2 := b.CalculateHash()
	if h1 != h2 {
		t.Errorf("hash not deterministic: %s != %s", h1, h2)
	}
}

// 2. Mining target — mined block hash must meet difficulty prefix
func TestMiningTarget(t *testing.T) {
	b := block.Block{
		Index:        1,
		Timestamp:    1700000001,
		Transactions: []transaction.Transaction{},
		PreviousHash: "abc123",
		Nonce:        0,
	}
	mining.Mine(&b, 2)
	if !strings.HasPrefix(b.Hash, "00") {
		t.Errorf("mined hash does not meet difficulty: %s", b.Hash)
	}
}

// 3a. Honest chain validates as valid
func TestHonestChainValid(t *testing.T) {
	bc := blockchain.NewBlockchain(3, 0)
	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	bc.AddTransaction(tx)
	bc.MineBlock()

	valid, idx := validation.IsValid(bc)
	if !valid {
		t.Errorf("honest chain should be valid, failed at block %d", idx)
	}
}

// 3b. Tampered block fails validation
func TestTamperedChainInvalid(t *testing.T) {
	bc := blockchain.NewBlockchain(3, 0)
	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	bc.AddTransaction(tx)
	bc.MineBlock()

	blocks := bc.BlocksCopy()
	blocks[1].Transactions[0].Amount = 9999
	bc.SetBlocks(blocks)

	valid, _ := validation.IsValid(bc)
	if valid {
		t.Error("tampered chain should be invalid")
	}
}

// 4a. Overspend rejected
func TestOverspendRejected(t *testing.T) {
	bc := blockchain.NewBlockchain(3, 0)
	tx := signedTx("Alice", "Bob", 50)
	err := bc.AddTransaction(tx)
	if err == nil {
		t.Error("overspend should be rejected")
	}
}

// 4b. Negative amount rejected
func TestNegativeAmountRejected(t *testing.T) {
	bc := blockchain.NewBlockchain(3, 0)
	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", -10)
	err := bc.AddTransaction(tx)
	if err == nil {
		t.Error("negative amount should be rejected")
	}
}

// 4c. FAUCET can fund accounts freely
func TestFaucetAccepted(t *testing.T) {
	bc := blockchain.NewBlockchain(3, 0)
	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	err := bc.AddTransaction(tx)
	if err != nil {
		t.Errorf("faucet transaction should be accepted: %v", err)
	}
}

// 5a. Signed transaction is accepted by blockchain
func TestSignedTransactionAccepted(t *testing.T) {
	bc := blockchain.NewBlockchain(3, 0)
	fund := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	bc.AddTransaction(fund)
	bc.MineBlock()

	tx := signedTx("Alice", "Bob", 40)
	if err := bc.AddTransaction(tx); err != nil {
		t.Errorf("signed transaction should be accepted: %v", err)
	}
}

// 5b. Unsigned non-FAUCET transaction is rejected
func TestUnsignedTransactionRejected(t *testing.T) {
	bc := blockchain.NewBlockchain(3, 0)
	fund := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	bc.AddTransaction(fund)
	bc.MineBlock()

	tx := transaction.NewTransaction("Alice", "Bob", 40)
	if err := bc.AddTransaction(tx); err == nil {
		t.Error("unsigned transaction should be rejected")
	}
}

// 5c. Tampered signed transaction is rejected
func TestTamperedSignatureRejected(t *testing.T) {
	bc := blockchain.NewBlockchain(3, 0)
	fund := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	bc.AddTransaction(fund)
	bc.MineBlock()

	tx := signedTx("Alice", "Bob", 40)
	tx.Amount = 99
	if err := bc.AddTransaction(tx); err == nil {
		t.Error("tampered transaction should be rejected")
	}
}

// 5d. Chain with signed transactions validates correctly
func TestSignedChainValid(t *testing.T) {
	bc := blockchain.NewBlockchain(3, 0)
	fund := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	bc.AddTransaction(fund)
	bc.MineBlock()

	// Sleep ensures the second block gets a strictly greater Unix timestamp.
	time.Sleep(time.Second)

	tx := signedTx("Alice", "Bob", 40)
	bc.AddTransaction(tx)
	bc.MineBlock()

	valid, idx := validation.IsValid(bc)
	if !valid {
		t.Errorf("signed chain should be valid, failed at block %d", idx)
	}
}
