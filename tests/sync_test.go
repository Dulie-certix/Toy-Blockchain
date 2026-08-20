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

// syncFrom triggers POST /sync on hs, asking it to sync from peerAddr.
func syncFrom(t *testing.T, hs *httptest.Server, peerAddr string) int {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"address": peerAddr})
	resp, err := http.Post(hs.URL+"/sync", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST /sync: %v", err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// TestSyncBasic — B syncs from A and gets A's longer chain.
func TestSyncBasic(t *testing.T) {
	_, hsA := newBlockGossipServer(t)
	_, hsB := newBlockGossipServer(t)

	// Mine 2 blocks on A with a 1s gap to satisfy the timestamp invariant.
	fundAndMine(t, hsA)
	time.Sleep(time.Second)
	fundAndMine(t, hsA)

	if got := blockCount(t, hsA); got != 3 {
		t.Fatalf("node A: expected 3 blocks, got %d", got)
	}
	if got := blockCount(t, hsB); got != 1 {
		t.Fatalf("node B: expected 1 block before sync, got %d", got)
	}

	code := syncFrom(t, hsB, hostPort(hsA))
	if code != http.StatusOK {
		t.Fatalf("POST /sync: expected 200, got %d", code)
	}

	if got := blockCount(t, hsB); got != 3 {
		t.Errorf("node B: expected 3 blocks after sync, got %d", got)
	}
}

// TestSyncAlreadyUpToDate — syncing from a peer with equal/shorter chain returns 200 "already up to date".
func TestSyncAlreadyUpToDate(t *testing.T) {
	_, hsA := newBlockGossipServer(t)
	_, hsB := newBlockGossipServer(t)

	// Both have only genesis — B syncs from A
	resp, err := http.Post(hsB.URL+"/sync", "application/json",
		bytes.NewBufferString(`{"address":"`+hostPort(hsA)+`"}`))
	if err != nil {
		t.Fatalf("POST /sync: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var body map[string]any
	json.NewDecoder(resp.Body).Decode(&body)
	if body["status"] != "already up to date" {
		t.Errorf("expected 'already up to date', got %v", body["status"])
	}
}

// TestSyncInvalidChainRejected — a node serving a tampered chain is rejected.
func TestSyncInvalidChainRejected(t *testing.T) {
	// Build a node with a tampered chain manually
	bc := blockchain.NewBlockchain(3, 0)
	kp, _ := node.GenerateKeyPair()
	peers := node.NewPeerSet("")
	srvBad := node.NewServer(bc, kp, peers, "", "", 0)

	// Add a block with a bad hash directly into the blockchain
	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	bc.AddTransaction(tx)
	bc.MineBlock()
	// Tamper the stored block's amount — hash will no longer match
	blocks := bc.BlocksCopy()
	blocks[1].Transactions[0].Amount = 9999
	bc.SetBlocks(blocks)

	hsBad := httptest.NewServer(srvBad)
	defer hsBad.Close()
	_ = srvBad

	_, hsB := newBlockGossipServer(t)

	code := syncFrom(t, hsB, hostPort(hsBad))
	if code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid chain, got %d", code)
	}

	// B's chain must be unchanged (still genesis only)
	if got := blockCount(t, hsB); got != 1 {
		t.Errorf("node B: expected 1 block after rejected sync, got %d", got)
	}
}

// TestSyncMissingAddress — POST /sync without address returns 400.
func TestSyncMissingAddress(t *testing.T) {
	_, hs := newBlockGossipServer(t)
	resp, err := http.Post(hs.URL+"/sync", "application/json", bytes.NewBufferString(`{}`))
	if err != nil {
		t.Fatalf("POST /sync: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
}

// TestSyncWrongMethod — GET /sync returns 405.
func TestSyncWrongMethod(t *testing.T) {
	_, hs := newBlockGossipServer(t)
	resp, err := http.Get(hs.URL + "/sync")
	if err != nil {
		t.Fatalf("GET /sync: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", resp.StatusCode)
	}
}

// TestSyncSeenBlocksUpdated — after sync, gossiped blocks from the synced chain are ignored (208).
func TestSyncSeenBlocksUpdated(t *testing.T) {
	_, hsA := newBlockGossipServer(t)
	_, hsB := newBlockGossipServer(t)

	fundAndMine(t, hsA)

	// B syncs from A
	syncFrom(t, hsB, hostPort(hsA))

	// Fetch the block A mined and try to gossip it to B — should be 208 (already seen)
	resp, _ := http.Get(hsA.URL + "/blockchain")
	var blocks []json.RawMessage
	json.NewDecoder(resp.Body).Decode(&blocks)
	resp.Body.Close()

	r, err := http.Post(hsB.URL+"/blocks", "application/json", bytes.NewReader(blocks[1]))
	if err != nil {
		t.Fatalf("POST /blocks: %v", err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusAlreadyReported {
		t.Errorf("expected 208 after sync (block already seen), got %d", r.StatusCode)
	}
}
