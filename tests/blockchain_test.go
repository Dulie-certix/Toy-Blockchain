package tests

import (
	"strings"
	"testing"
	"toy-blockchain/block"
	"toy-blockchain/blockchain"
	"toy-blockchain/mining"
	"toy-blockchain/transaction"
	"toy-blockchain/validation"
)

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
	bc := blockchain.NewBlockchain()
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
	bc := blockchain.NewBlockchain()
	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	bc.AddTransaction(tx)
	bc.MineBlock()

	// tamper the amount directly in the stored block
	bc.Blocks[1].Transactions[0].Amount = 9999

	valid, _ := validation.IsValid(bc)
	if valid {
		t.Error("tampered chain should be invalid")
	}
}

// 4a. Overspend rejected
func TestOverspendRejected(t *testing.T) {
	bc := blockchain.NewBlockchain()
	// Alice has 0 balance — sending 50 should fail
	tx := transaction.NewTransaction("Alice", "Bob", 50)
	err := bc.AddTransaction(tx)
	if err == nil {
		t.Error("overspend should be rejected")
	}
}

// 4b. Negative amount rejected
func TestNegativeAmountRejected(t *testing.T) {
	bc := blockchain.NewBlockchain()
	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", -10)
	err := bc.AddTransaction(tx)
	if err == nil {
		t.Error("negative amount should be rejected")
	}
}

// 4c. FAUCET can fund accounts freely
func TestFaucetAccepted(t *testing.T) {
	bc := blockchain.NewBlockchain()
	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	err := bc.AddTransaction(tx)
	if err != nil {
		t.Errorf("faucet transaction should be accepted: %v", err)
	}
}
