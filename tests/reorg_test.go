package tests

import (
	"testing"
	"toy-blockchain/block"
	"toy-blockchain/blockchain"
	"toy-blockchain/mining"
	"toy-blockchain/node"
	"toy-blockchain/transaction"
)

// generateKeyPairForTest is a test helper that generates a keypair or fails.
func generateKeyPairForTest(t *testing.T) node.KeyPair {
	t.Helper()
	kp, err := node.GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	return kp
}

// mineBlock is a test helper that mines a single block directly onto bc.
func mineBlock(t *testing.T, bc *blockchain.Blockchain, txs []transaction.Transaction) block.Block {
	t.Helper()
	for _, tx := range txs {
		if err := bc.AddTransaction(tx); err != nil {
			t.Fatalf("AddTransaction: %v", err)
		}
	}
	if _, err := bc.MineBlock(); err != nil {
		t.Fatalf("MineBlock: %v", err)
	}
	return bc.GetLatestBlock()
}

// buildChain builds an independent chain of n blocks on top of genesis,
// using FAUCET transactions so no signing is needed.
func buildChain(t *testing.T, n int) *blockchain.Blockchain {
	t.Helper()
	bc := blockchain.NewBlockchain(3, 0)
	for i := 0; i < n; i++ {
		tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 10)
		mineBlock(t, bc, []transaction.Transaction{tx})
		if i < n-1 {
			// Ensure strictly increasing timestamps for multi-block chains.
			blocks := bc.BlocksCopy()
			blocks[len(blocks)-1].Timestamp = blocks[len(blocks)-2].Timestamp + int64(i+1)
			blocks[len(blocks)-1].Hash = blocks[len(blocks)-1].CalculateHash()
			bc.SetBlocks(blocks)
		}
	}
	return bc
}

// buildValidCompetingBlock mines a valid block that forks off prevHash at index,
// using a timestamp offset to guarantee a different hash from any existing block.
func buildValidCompetingBlock(t *testing.T, prevHash string, index int, tsOffset int64) block.Block {
	t.Helper()
	tx := transaction.NewTransaction(blockchain.Faucet, "Charlie", 20)
	b := block.Block{
		Index:        index,
		Timestamp:    1700000000 + tsOffset,
		Transactions: []transaction.Transaction{tx},
		PreviousHash: prevHash,
		Nonce:        0,
	}
	mining.Mine(&b, mining.ActiveDifficulty)
	return b
}

// --- Unit tests on Reorganize() ---

// TestReorgReplacesChain — Reorganize replaces local chain with a longer valid candidate.
func TestReorgReplacesChain(t *testing.T) {
	local := blockchain.NewBlockchain(3, 0)
	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	mineBlock(t, local, []transaction.Transaction{tx})

	// Build a longer competing chain from genesis
	competing := blockchain.NewBlockchain(3, 0)
	for i := 0; i < 3; i++ {
		tx2 := transaction.NewTransaction(blockchain.Faucet, "Bob", 10)
		competing.AddTransaction(tx2)
		competing.MineBlock()
		if i > 0 {
			blocks := competing.BlocksCopy()
			blocks[len(blocks)-1].Timestamp =
				blocks[len(blocks)-2].Timestamp + int64(i+1)
			blocks[len(blocks)-1].Hash =
				blocks[len(blocks)-1].CalculateHash()
			competing.SetBlocks(blocks)
		}
	}

	result, err := local.Reorganize(competing.BlocksCopy())
	if err != nil {
		t.Fatalf("Reorganize: %v", err)
	}
	if local.Size() != competing.Size() {
		t.Errorf("expected chain size %d, got %d", competing.Size(), local.Size())
	}
	if len(result.OrphanedBlocks) != 1 {
		t.Errorf("expected 1 orphaned block, got %d", len(result.OrphanedBlocks))
	}
}

// TestReorgRejectsShortChain — Reorganize rejects a candidate that is not longer.
func TestReorgRejectsShortChain(t *testing.T) {
	local := blockchain.NewBlockchain(3, 0)
	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	mineBlock(t, local, []transaction.Transaction{tx})

	shorter := blockchain.NewBlockchain(3, 0) // only genesis
	_, err := local.Reorganize(shorter.BlocksCopy())
	if err == nil {
		t.Error("expected error for shorter candidate chain, got nil")
	}
}

// TestReorgOrphanedBlocksIdentified — orphaned blocks are correctly identified.
func TestReorgOrphanedBlocksIdentified(t *testing.T) {
	local := blockchain.NewBlockchain(3, 0)
	// Mine 2 blocks on local
	for i := 0; i < 2; i++ {
		tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 10)
		local.AddTransaction(tx)
		local.MineBlock()
		blocks := local.BlocksCopy()
		blocks[len(blocks)-1].Timestamp =
			blocks[len(blocks)-2].Timestamp + int64(i+1)
		blocks[len(blocks)-1].Hash =
			blocks[len(blocks)-1].CalculateHash()
		local.SetBlocks(blocks)
	}

	// Build a 4-block competing chain from genesis (longer)
	competing := blockchain.NewBlockchain(3, 0)
	for i := 0; i < 3; i++ {
		tx2 := transaction.NewTransaction(blockchain.Faucet, "Bob", 5)
		competing.AddTransaction(tx2)
		competing.MineBlock()
		blocks2 := competing.BlocksCopy()
		blocks2[len(blocks2)-1].Timestamp =
			blocks2[len(blocks2)-2].Timestamp + int64(i+1)
		blocks2[len(blocks2)-1].Hash =
			blocks2[len(blocks2)-1].CalculateHash()
		competing.SetBlocks(blocks2)
	}

	result, err := local.Reorganize(competing.BlocksCopy())
	if err != nil {
		t.Fatalf("Reorganize: %v", err)
	}
	// Local had 2 blocks after genesis → 2 orphaned
	if len(result.OrphanedBlocks) != 2 {
		t.Errorf("expected 2 orphaned blocks, got %d", len(result.OrphanedBlocks))
	}
}

// TestReorgRescuesOrphanedTransactions — non-FAUCET txs from orphaned blocks
// that are still valid are returned to the pending pool.
func TestReorgRescuesOrphanedTransactions(t *testing.T) {
	local := blockchain.NewBlockchain(3, 0)

	// Fund Alice via FAUCET on local
	fund := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	mineBlock(t, local, []transaction.Transaction{fund})

	// Alice sends to Bob — signed
	kp := generateKeyPairForTest(t)
	aliceTx := transaction.NewTransaction("Alice", "Bob", 40)
	aliceTx.Sign(kp.PrivateKey)
	mineBlock(t, local, []transaction.Transaction{aliceTx})

	// Build a longer competing chain that also funds Alice but does NOT include aliceTx
	competing := blockchain.NewBlockchain(3, 0)
	for i := 0; i < 3; i++ {
		tx2 := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
		competing.AddTransaction(tx2)
		competing.MineBlock()
		blocks := competing.BlocksCopy()
		blocks[len(blocks)-1].Timestamp =
			blocks[len(blocks)-2].Timestamp + int64(i+1)
		blocks[len(blocks)-1].Hash =
			blocks[len(blocks)-1].CalculateHash()
		competing.SetBlocks(blocks)
	}

	result, err := local.Reorganize(competing.BlocksCopy())
	if err != nil {
		t.Fatalf("Reorganize: %v", err)
	}
	// aliceTx should be rescued (Alice has balance in new chain from FAUCET)
	found := false
	for _, tx := range result.RescuedTransactions {
		if tx.ID == aliceTx.ID {
			found = true
		}
	}
	if !found {
		t.Error("expected aliceTx to be rescued into pending pool")
	}
	// aliceTx should now be in pending
	pendingIDs := make(map[string]struct{})
	for _, tx := range local.Pending {
		pendingIDs[tx.ID] = struct{}{}
	}
	if _, ok := pendingIDs[aliceTx.ID]; !ok {
		t.Error("aliceTx should be in pending pool after reorg")
	}
}

// TestReorgFaucetTxNotRescued — FAUCET transactions are never re-pooled.
func TestReorgFaucetTxNotRescued(t *testing.T) {
	local := blockchain.NewBlockchain(3, 0)
	faucetTx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	mineBlock(t, local, []transaction.Transaction{faucetTx})

	competing := blockchain.NewBlockchain(3, 0)
	for i := 0; i < 2; i++ {
		tx2 := transaction.NewTransaction(blockchain.Faucet, "Bob", 5)
		competing.AddTransaction(tx2)
		competing.MineBlock()
		blocks := competing.BlocksCopy()
		blocks[len(blocks)-1].Timestamp =
			blocks[len(blocks)-2].Timestamp + int64(i+1)
		blocks[len(blocks)-1].Hash =
			blocks[len(blocks)-1].CalculateHash()
		competing.SetBlocks(blocks)
	}

	result, err := local.Reorganize(competing.BlocksCopy())
	if err != nil {
		t.Fatalf("Reorganize: %v", err)
	}
	for _, tx := range result.RescuedTransactions {
		if tx.Sender == blockchain.Faucet {
			t.Error("FAUCET transaction should never be rescued")
		}
	}
}

// TestReorgLedgerRebuilt — after reorg, GetBalance reflects the new chain.
func TestReorgLedgerRebuilt(t *testing.T) {
	local := blockchain.NewBlockchain(3, 0)
	// Fund Alice 100 on local chain
	fund := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	mineBlock(t, local, []transaction.Transaction{fund})

	// Competing chain funds Bob 200 instead
	competing := blockchain.NewBlockchain(3, 0)
	for i := 0; i < 2; i++ {
		tx2 := transaction.NewTransaction(blockchain.Faucet, "Bob", 200)
		competing.AddTransaction(tx2)
		competing.MineBlock()
		blocks := competing.BlocksCopy()
		blocks[len(blocks)-1].Timestamp =
			blocks[len(blocks)-2].Timestamp + int64(i+1)
		blocks[len(blocks)-1].Hash =
			blocks[len(blocks)-1].CalculateHash()
		competing.SetBlocks(blocks)
	}

	if _, err := local.Reorganize(competing.BlocksCopy()); err != nil {
		t.Fatalf("Reorganize: %v", err)
	}

	// After reorg: Alice should have 0 (her tx is orphaned), Bob should have 400
	if bal := local.GetBalance("Alice"); bal != 0 {
		t.Errorf("Alice: expected 0 after reorg, got %d", bal)
	}
	if bal := local.GetBalance("Bob"); bal != 400 {
		t.Errorf("Bob: expected 400 after reorg, got %d", bal)
	}
}
