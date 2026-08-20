package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"toy-blockchain/blockchain"
	"toy-blockchain/node"
	"toy-blockchain/transaction"
)

// newBlockGossipServer builds a Server + real httptest.Server pair.
func newBlockGossipServer(t *testing.T) (*node.Server, *httptest.Server) {
	t.Helper()
	bc := blockchain.NewBlockchain(3, 0)
	kp, _ := node.GenerateKeyPair()
	peers := node.NewPeerSet("")
	srv := node.NewServer(bc, kp, peers, "", "", 0)
	hs := httptest.NewServer(srv)
	t.Cleanup(hs.Close)
	return srv, hs
}

// mineViaHTTP calls POST /mine and returns the status code.
func mineViaHTTP(t *testing.T, hs *httptest.Server) int {
	t.Helper()
	resp, err := http.Post(hs.URL+"/mine", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /mine: %v", err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// blockCount returns the number of blocks on a node via GET /status.
func blockCount(t *testing.T, hs *httptest.Server) int {
	t.Helper()
	resp, err := http.Get(hs.URL + "/status")
	if err != nil {
		t.Fatalf("GET /status: %v", err)
	}
	defer resp.Body.Close()
	var body map[string]any
	json.NewDecoder(resp.Body).Decode(&body)
	return int(body["blocks"].(float64))
}

// fundAndMine adds a FAUCET tx then mines it via HTTP on the given server.
func fundAndMine(t *testing.T, hs *httptest.Server) {
	t.Helper()
	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	body, _ := json.Marshal(tx)
	resp, err := http.Post(hs.URL+"/transactions", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST /transactions: %v", err)
	}
	resp.Body.Close()

	if code := mineViaHTTP(t, hs); code != http.StatusCreated {
		t.Fatalf("POST /mine: expected 201, got %d", code)
	}
}

// TestBlockGossipPropagation — block mined on A propagates to B.
func TestBlockGossipPropagation(t *testing.T) {
	_, hsA := newBlockGossipServer(t)
	_, hsB := newBlockGossipServer(t)

	addPeer(t, hsA, hostPort(hsB))

	fundAndMine(t, hsA)
	time.Sleep(200 * time.Millisecond)

	// B should now have 2 blocks (genesis + mined)
	if got := blockCount(t, hsB); got != 2 {
		t.Errorf("node B: expected 2 blocks, got %d", got)
	}
}

// TestBlockGossipNoDuplicate — sending the same block twice returns 208 the second time.
func TestBlockGossipNoDuplicate(t *testing.T) {
	_, hsA := newBlockGossipServer(t)

	fundAndMine(t, hsA)

	// Fetch the mined block from A's chain
	resp, err := http.Get(hsA.URL + "/blockchain")
	if err != nil {
		t.Fatalf("GET /blockchain: %v", err)
	}
	var blocks []json.RawMessage
	json.NewDecoder(resp.Body).Decode(&blocks)
	resp.Body.Close()

	if len(blocks) < 2 {
		t.Fatalf("expected at least 2 blocks, got %d", len(blocks))
	}
	minedBlock := blocks[1] // index 1 = first mined block

	post := func() int {
		r, err := http.Post(hsA.URL+"/blocks", "application/json", bytes.NewReader(minedBlock))
		if err != nil {
			t.Fatalf("POST /blocks: %v", err)
		}
		r.Body.Close()
		return r.StatusCode
	}

	// First POST — already seen (mined locally), expect 208
	if code := post(); code != http.StatusAlreadyReported {
		t.Errorf("first POST /blocks: expected 208, got %d", code)
	}
	// Second POST — still 208
	if code := post(); code != http.StatusAlreadyReported {
		t.Errorf("second POST /blocks: expected 208, got %d", code)
	}
	// Block count must still be 2
	if got := blockCount(t, hsA); got != 2 {
		t.Errorf("expected 2 blocks, got %d", got)
	}
}

// TestBlockGossipNoLoop — A↔B wired both ways; each ends up with exactly 2 blocks.
func TestBlockGossipNoLoop(t *testing.T) {
	_, hsA := newBlockGossipServer(t)
	_, hsB := newBlockGossipServer(t)

	addPeer(t, hsA, hostPort(hsB))
	addPeer(t, hsB, hostPort(hsA))

	fundAndMine(t, hsA)
	time.Sleep(300 * time.Millisecond)

	if got := blockCount(t, hsA); got != 2 {
		t.Errorf("node A: expected 2 blocks, got %d", got)
	}
	if got := blockCount(t, hsB); got != 2 {
		t.Errorf("node B: expected 2 blocks, got %d", got)
	}
}

// TestBlockGossipMultiplePeers — block mined on A propagates to both B and C.
func TestBlockGossipMultiplePeers(t *testing.T) {
	_, hsA := newBlockGossipServer(t)
	_, hsB := newBlockGossipServer(t)
	_, hsC := newBlockGossipServer(t)

	addPeer(t, hsA, hostPort(hsB))
	addPeer(t, hsA, hostPort(hsC))

	fundAndMine(t, hsA)
	time.Sleep(200 * time.Millisecond)

	if got := blockCount(t, hsB); got != 2 {
		t.Errorf("node B: expected 2 blocks, got %d", got)
	}
	if got := blockCount(t, hsC); got != 2 {
		t.Errorf("node C: expected 2 blocks, got %d", got)
	}
}

// TestBlockGossipInvalidBlockRejected — a tampered block is rejected with 400.
func TestBlockGossipInvalidBlockRejected(t *testing.T) {
	_, hsA := newBlockGossipServer(t)
	_, hsB := newBlockGossipServer(t)

	addPeer(t, hsA, hostPort(hsB))

	fundAndMine(t, hsA)
	time.Sleep(100 * time.Millisecond)

	// Fetch the valid block then tamper its hash
	resp, _ := http.Get(hsA.URL + "/blockchain")
	var blocks []map[string]any
	json.NewDecoder(resp.Body).Decode(&blocks)
	resp.Body.Close()

	tampered := blocks[1]
	tampered["Hash"] = "0000000000000000000000000000000000000000000000000000000000000000"

	body, _ := json.Marshal(tampered)
	r, err := http.Post(hsB.URL+"/blocks", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST /blocks: %v", err)
	}
	r.Body.Close()

	if r.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 for tampered block, got %d", r.StatusCode)
	}
}

// TestMineEndpointNoPending — POST /mine with no pending txs returns 400.
func TestMineEndpointNoPending(t *testing.T) {
	_, hs := newBlockGossipServer(t)
	if code := mineViaHTTP(t, hs); code != http.StatusBadRequest {
		t.Errorf("expected 400 when no pending txs, got %d", code)
	}
}

// TestBlockGossipWrongMethod — GET /blocks and GET /mine return 405.
func TestBlockGossipWrongMethod(t *testing.T) {
	_, hs := newBlockGossipServer(t)
	for _, path := range []string{"/blocks", "/mine"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		// Use ServeHTTP directly for method check
		resp, err := http.Get(hs.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		resp.Body.Close()
		_ = req
		_ = rec
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("GET %s: expected 405, got %d", path, resp.StatusCode)
		}
	}
}
