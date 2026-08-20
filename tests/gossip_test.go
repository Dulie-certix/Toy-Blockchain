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

// newGossipServer builds a Server backed by a real httptest.Server so that
// broadcast HTTP calls from peers actually reach it.
func newGossipServer(t *testing.T) (*node.Server, *httptest.Server) {
	t.Helper()
	bc := blockchain.NewBlockchain(3, 0)
	kp, _ := node.GenerateKeyPair()
	peers := node.NewPeerSet("") // self-addr unused in tests
	srv := node.NewServer(bc, kp, peers, "", "", 0)
	hs := httptest.NewServer(srv)
	t.Cleanup(hs.Close)
	return srv, hs
}

// postTx sends a transaction to the given httptest server and returns the status code.
func postTx(t *testing.T, hs *httptest.Server, tx transaction.Transaction) int {
	t.Helper()
	body, _ := json.Marshal(tx)
	resp, err := http.Post(hs.URL+"/transactions", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST /transactions: %v", err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// pendingCount returns the number of pending transactions on a server via GET /status.
func pendingCount(t *testing.T, hs *httptest.Server) int {
	t.Helper()
	resp, err := http.Get(hs.URL + "/status")
	if err != nil {
		t.Fatalf("GET /status: %v", err)
	}
	defer resp.Body.Close()
	var body map[string]any
	json.NewDecoder(resp.Body).Decode(&body)
	return int(body["pending"].(float64))
}

// addPeer registers peerURL as a peer of srv via POST /peers.
func addPeer(t *testing.T, hs *httptest.Server, peerAddr string) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"address": peerAddr})
	resp, err := http.Post(hs.URL+"/peers", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST /peers: %v", err)
	}
	resp.Body.Close()
}

// hostPort strips the scheme from an httptest URL to get "host:port".
func hostPort(hs *httptest.Server) string {
	return hs.Listener.Addr().String()
}

// TestGossipPropagation — a tx sent to node A propagates to node B.
func TestGossipPropagation(t *testing.T) {
	_, hsA := newGossipServer(t)
	_, hsB := newGossipServer(t)

	// A knows about B
	addPeer(t, hsA, hostPort(hsB))

	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	code := postTx(t, hsA, tx)
	if code != http.StatusCreated {
		t.Fatalf("expected 201 on node A, got %d", code)
	}

	// Give the goroutine time to deliver
	time.Sleep(100 * time.Millisecond)

	if got := pendingCount(t, hsB); got != 1 {
		t.Errorf("node B: expected 1 pending tx, got %d", got)
	}
}

// TestGossipNoDuplicate — re-sending the same tx ID to a node returns 208 and
// does not add it to the pending pool a second time.
func TestGossipNoDuplicate(t *testing.T) {
	_, hs := newGossipServer(t)

	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)

	if code := postTx(t, hs, tx); code != http.StatusCreated {
		t.Fatalf("first POST: expected 201, got %d", code)
	}
	if code := postTx(t, hs, tx); code != http.StatusAlreadyReported {
		t.Fatalf("second POST: expected 208, got %d", code)
	}
	if got := pendingCount(t, hs); got != 1 {
		t.Errorf("expected 1 pending tx after duplicate, got %d", got)
	}
}

// TestGossipNoLoop — A→B→A does not cause infinite re-broadcast.
// A sends tx; B receives it and tries to forward back to A; A ignores it (208).
// Pending count on both nodes must be exactly 1.
func TestGossipNoLoop(t *testing.T) {
	_, hsA := newGossipServer(t)
	_, hsB := newGossipServer(t)

	// Wire both directions
	addPeer(t, hsA, hostPort(hsB))
	addPeer(t, hsB, hostPort(hsA))

	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	if code := postTx(t, hsA, tx); code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", code)
	}

	time.Sleep(200 * time.Millisecond)

	if got := pendingCount(t, hsA); got != 1 {
		t.Errorf("node A: expected 1 pending tx, got %d", got)
	}
	if got := pendingCount(t, hsB); got != 1 {
		t.Errorf("node B: expected 1 pending tx, got %d", got)
	}
}

// TestGossipInvalidTxNotPropagated — an invalid (unsigned) tx is rejected at
// node A and never reaches node B.
func TestGossipInvalidTxNotPropagated(t *testing.T) {
	_, hsA := newGossipServer(t)
	_, hsB := newGossipServer(t)

	addPeer(t, hsA, hostPort(hsB))

	tx := transaction.NewTransaction("Alice", "Bob", 50) // unsigned, Alice has no balance
	if code := postTx(t, hsA, tx); code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", code)
	}

	time.Sleep(100 * time.Millisecond)

	if got := pendingCount(t, hsB); got != 0 {
		t.Errorf("node B: expected 0 pending txs, got %d", got)
	}
}

// TestGossipMultiplePeers — tx sent to A propagates to both B and C.
func TestGossipMultiplePeers(t *testing.T) {
	_, hsA := newGossipServer(t)
	_, hsB := newGossipServer(t)
	_, hsC := newGossipServer(t)

	addPeer(t, hsA, hostPort(hsB))
	addPeer(t, hsA, hostPort(hsC))

	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	if code := postTx(t, hsA, tx); code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", code)
	}

	time.Sleep(100 * time.Millisecond)

	if got := pendingCount(t, hsB); got != 1 {
		t.Errorf("node B: expected 1 pending tx, got %d", got)
	}
	if got := pendingCount(t, hsC); got != 1 {
		t.Errorf("node C: expected 1 pending tx, got %d", got)
	}
}
