package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"
	"toy-blockchain/blockchain"
	"toy-blockchain/transaction"
)

// TestConcurrentAddTransaction — many goroutines call AddTransaction simultaneously.
func TestConcurrentAddTransaction(t *testing.T) {
	bc := blockchain.NewBlockchain(3, 0)
	const n = 50
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 1)
			bc.AddTransaction(tx)
		}()
	}
	wg.Wait()
	if bc.PendingCount() != n {
		t.Errorf("expected %d pending, got %d", n, bc.PendingCount())
	}
}

// TestConcurrentMineAndRead — one goroutine mines while others read Size/GetLatestBlock.
func TestConcurrentMineAndRead(t *testing.T) {
	bc := blockchain.NewBlockchain(3, 0)
	// Pre-load pending so MineBlock won't fail on first call.
	bc.AddTransaction(transaction.NewTransaction(blockchain.Faucet, "Alice", 1))

	var wg sync.WaitGroup
	// readers
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_ = bc.Size()
				_ = bc.GetLatestBlock()
				_ = bc.PendingCount()
			}
		}()
	}
	// one miner
	wg.Add(1)
	go func() {
		defer wg.Done()
		bc.MineBlock() //nolint:errcheck
	}()

	wg.Wait()
}

// TestConcurrentGetBalance — many goroutines read balances while one mines.
func TestConcurrentGetBalance(t *testing.T) {
	bc := blockchain.NewBlockchain(3, 0)
	bc.AddTransaction(transaction.NewTransaction(blockchain.Faucet, "Alice", 100))
	bc.MineBlock() //nolint:errcheck

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = bc.GetBalance("Alice")
		}()
	}
	wg.Wait()
}

// TestConcurrentHTTPTransactions — many concurrent POST /transactions to one node.
func TestConcurrentHTTPTransactions(t *testing.T) {
	_, hs := newBlockGossipServer(t)

	const n = 20
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 1)
			body, _ := json.Marshal(tx)
			resp, err := http.Post(hs.URL+"/transactions", "application/json", bytes.NewReader(body))
			if err == nil {
				resp.Body.Close()
			}
		}()
	}
	wg.Wait()
}

// TestConcurrentHTTPMineAndStatus — POST /mine and GET /status run concurrently.
func TestConcurrentHTTPMineAndStatus(t *testing.T) {
	_, hs := newBlockGossipServer(t)

	// Seed pending pool.
	for i := 0; i < 5; i++ {
		tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 1)
		body, _ := json.Marshal(tx)
		resp, _ := http.Post(hs.URL+"/transactions", "application/json", bytes.NewReader(body))
		resp.Body.Close()
	}

	var wg sync.WaitGroup
	// concurrent status readers
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := http.Get(hs.URL + "/status")
			if err == nil {
				resp.Body.Close()
			}
		}()
	}
	// concurrent miners (only one will succeed; others get 400 no-pending)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := http.Post(hs.URL+"/mine", "application/json", nil)
			if err == nil {
				resp.Body.Close()
			}
		}()
	}
	wg.Wait()
}

// TestConcurrentGossipAndMine — gossip tx delivery and mining run simultaneously.
func TestConcurrentGossipAndMine(t *testing.T) {
	_, hsA := newBlockGossipServer(t)
	_, hsB := newBlockGossipServer(t)
	addPeer(t, hsA, hostPort(hsB))

	var wg sync.WaitGroup
	// send 10 txs to A (which gossips to B)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 1)
			body, _ := json.Marshal(tx)
			resp, err := http.Post(hsA.URL+"/transactions", "application/json", bytes.NewReader(body))
			if err == nil {
				resp.Body.Close()
			}
		}()
	}
	wg.Wait()

	// wait for gossip to settle then mine
	time.Sleep(150 * time.Millisecond)
	resp, err := http.Post(hsA.URL+"/mine", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /mine: %v", err)
	}
	resp.Body.Close()
}

// TestConcurrentBlockReceiveAndMine — POST /blocks and POST /mine race on the same node.
func TestConcurrentBlockReceiveAndMine(t *testing.T) {
	_, hsA := newBlockGossipServer(t)
	_, hsB := newBlockGossipServer(t)

	// Mine a block on B to have something to send to A.
	fundAndMine(t, hsB)
	resp, _ := http.Get(hsB.URL + "/blockchain")
	var rawBlocks []json.RawMessage
	json.NewDecoder(resp.Body).Decode(&rawBlocks)
	resp.Body.Close()
	minedBlockData := rawBlocks[1]

	// Seed A's pending pool.
	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 1)
	body, _ := json.Marshal(tx)
	r, _ := http.Post(hsA.URL+"/transactions", "application/json", bytes.NewReader(body))
	r.Body.Close()

	var wg sync.WaitGroup
	// concurrently: mine on A and receive B's block on A
	wg.Add(2)
	go func() {
		defer wg.Done()
		resp, err := http.Post(hsA.URL+"/mine", "application/json", nil)
		if err == nil {
			resp.Body.Close()
		}
	}()
	go func() {
		defer wg.Done()
		resp, err := http.Post(hsA.URL+"/blocks", "application/json", bytes.NewReader(minedBlockData))
		if err == nil {
			resp.Body.Close()
		}
	}()
	wg.Wait()
	// Node A must still have a valid chain — just verify it doesn't crash/race.
	if blockCount(t, hsA) < 1 {
		t.Error("node A lost its chain")
	}
}

// TestConcurrentSeenSets — duplicate tx and block submissions from many goroutines.
func TestConcurrentSeenSets(t *testing.T) {
	_, hs := newBlockGossipServer(t)
	fundAndMine(t, hs)

	// Fetch the mined block.
	resp, _ := http.Get(hs.URL + "/blockchain")
	var rawBlocks []json.RawMessage
	json.NewDecoder(resp.Body).Decode(&rawBlocks)
	resp.Body.Close()
	minedBlock := rawBlocks[1]

	// Same tx sent concurrently — only one 201, rest 208 or 400.
	tx := transaction.NewTransaction(blockchain.Faucet, "Bob", 5)
	txBody, _ := json.Marshal(tx)

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := http.Post(hs.URL+"/transactions", "application/json", bytes.NewReader(txBody))
			if err == nil {
				r.Body.Close()
			}
		}()
	}
	// Same block sent concurrently — all should be 208 (already seen from mine).
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := http.Post(hs.URL+"/blocks", "application/json", bytes.NewReader(minedBlock))
			if err == nil {
				r.Body.Close()
			}
		}()
	}
	wg.Wait()
}
