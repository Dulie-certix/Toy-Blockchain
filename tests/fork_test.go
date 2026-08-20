package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"toy-blockchain/blockchain"
	"toy-blockchain/mining"
	"toy-blockchain/transaction"
)

// buildCompetingBlock mines a valid block on top of the given previousHash
// at the given index, using a different timestamp to produce a different hash.
func buildCompetingBlock(t *testing.T, prevHash string, index int, ts int64) []byte {
	t.Helper()
	bc := blockchain.NewBlockchain(3, 0)
	tx := transaction.NewTransaction(blockchain.Faucet, "Bob", 50)
	bc.AddTransaction(tx)

	b := bc.Blocks[0] // reuse genesis as scaffold
	b.Index = index
	b.PreviousHash = prevHash
	b.Timestamp = ts
	b.Transactions = bc.Pending
	b.Nonce = 0
	mining.Mine(&b, mining.ActiveDifficulty)

	data, _ := json.Marshal(b)
	return data
}

// forkCount returns the number of forks recorded on a node via GET /forks.
func forkCount(t *testing.T, hs *httptest.Server) int {
	t.Helper()
	resp, err := http.Get(hs.URL + "/forks")
	if err != nil {
		t.Fatalf("GET /forks: %v", err)
	}
	defer resp.Body.Close()
	var body map[string]any
	json.NewDecoder(resp.Body).Decode(&body)
	list, _ := body["forks"].([]any)
	return len(list)
}

// TestForkDetected — a competing block at the same height triggers 409 and is recorded.
func TestForkDetected(t *testing.T) {
	_, hs := newBlockGossipServer(t)

	// Mine one block on the node
	fundAndMine(t, hs)

	// Fetch the tip's hash to build a competing block on top of genesis
	resp, _ := http.Get(hs.URL + "/blockchain")
	var blocks []map[string]any
	json.NewDecoder(resp.Body).Decode(&blocks)
	resp.Body.Close()

	genesisHash := blocks[0]["Hash"].(string)
	tipIndex := 1

	// Build a competing block at index 1 with a different timestamp
	competing := buildCompetingBlock(t, genesisHash, tipIndex, time.Now().Unix()+999)

	r, err := http.Post(hs.URL+"/blocks", "application/json", bytes.NewReader(competing))
	if err != nil {
		t.Fatalf("POST /blocks: %v", err)
	}
	r.Body.Close()

	if r.StatusCode != http.StatusConflict {
		t.Errorf("expected 409 Conflict for fork, got %d", r.StatusCode)
	}

	if got := forkCount(t, hs); got != 1 {
		t.Errorf("expected 1 fork recorded, got %d", got)
	}
}

// TestForkResponseBody — 409 response contains height, local, and incoming fields.
func TestForkResponseBody(t *testing.T) {
	_, hs := newBlockGossipServer(t)
	fundAndMine(t, hs)

	resp, _ := http.Get(hs.URL + "/blockchain")
	var blocks []map[string]any
	json.NewDecoder(resp.Body).Decode(&blocks)
	resp.Body.Close()

	genesisHash := blocks[0]["Hash"].(string)
	competing := buildCompetingBlock(t, genesisHash, 1, time.Now().Unix()+999)

	r, err := http.Post(hs.URL+"/blocks", "application/json", bytes.NewReader(competing))
	if err != nil {
		t.Fatalf("POST /blocks: %v", err)
	}
	defer r.Body.Close()

	if r.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409, got %d", r.StatusCode)
	}
	var body map[string]any
	json.NewDecoder(r.Body).Decode(&body)

	if body["error"] != "fork detected" {
		t.Errorf("expected error='fork detected', got %v", body["error"])
	}
	if _, ok := body["height"]; !ok {
		t.Error("missing 'height' in fork response")
	}
	if _, ok := body["local"]; !ok {
		t.Error("missing 'local' in fork response")
	}
	if _, ok := body["incoming"]; !ok {
		t.Error("missing 'incoming' in fork response")
	}
}

// TestForkNoDuplicate — sending the same competing block twice records only one fork.
func TestForkNoDuplicate(t *testing.T) {
	_, hs := newBlockGossipServer(t)
	fundAndMine(t, hs)

	resp, _ := http.Get(hs.URL + "/blockchain")
	var blocks []map[string]any
	json.NewDecoder(resp.Body).Decode(&blocks)
	resp.Body.Close()

	genesisHash := blocks[0]["Hash"].(string)
	competing := buildCompetingBlock(t, genesisHash, 1, time.Now().Unix()+999)

	for i := 0; i < 3; i++ {
		r, _ := http.Post(hs.URL+"/blocks", "application/json", bytes.NewReader(competing))
		r.Body.Close()
	}

	if got := forkCount(t, hs); got != 1 {
		t.Errorf("expected 1 fork after 3 identical submissions, got %d", got)
	}
}

// TestNoForkForInvalidBlock — a block with a bad hash does not trigger fork detection.
func TestNoForkForInvalidBlock(t *testing.T) {
	_, hs := newBlockGossipServer(t)
	fundAndMine(t, hs)

	resp, _ := http.Get(hs.URL + "/blockchain")
	var blocks []map[string]any
	json.NewDecoder(resp.Body).Decode(&blocks)
	resp.Body.Close()

	// Send a block that references genesis but has a tampered hash
	genesisHash := blocks[0]["Hash"].(string)
	fake := map[string]any{
		"Index":        1,
		"Timestamp":    time.Now().Unix() + 999,
		"Transactions": []any{},
		"PreviousHash": genesisHash,
		"Nonce":        0,
		"Hash":         "0000000000000000000000000000000000000000000000000000000000000000",
	}
	body, _ := json.Marshal(fake)
	r, _ := http.Post(hs.URL+"/blocks", "application/json", bytes.NewReader(body))
	r.Body.Close()

	// Must be 400 (invalid), not 409 (fork)
	if r.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid block, got %d", r.StatusCode)
	}
	if got := forkCount(t, hs); got != 0 {
		t.Errorf("expected 0 forks for invalid block, got %d", got)
	}
}

// TestGetForksEmpty — GET /forks returns empty list when no forks detected.
func TestGetForksEmpty(t *testing.T) {
	_, hs := newBlockGossipServer(t)
	if got := forkCount(t, hs); got != 0 {
		t.Errorf("expected 0 forks on fresh node, got %d", got)
	}
}

// TestGetForksWrongMethod — POST /forks returns 405.
func TestGetForksWrongMethod(t *testing.T) {
	_, hs := newBlockGossipServer(t)
	resp, err := http.Post(hs.URL+"/forks", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /forks: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", resp.StatusCode)
	}
}

// TestForkDoesNotAffectMainChain — after a fork is detected, the main chain is unchanged.
func TestForkDoesNotAffectMainChain(t *testing.T) {
	_, hs := newBlockGossipServer(t)
	fundAndMine(t, hs)

	before := blockCount(t, hs)

	resp, _ := http.Get(hs.URL + "/blockchain")
	var blocks []map[string]any
	json.NewDecoder(resp.Body).Decode(&blocks)
	resp.Body.Close()

	genesisHash := blocks[0]["Hash"].(string)
	competing := buildCompetingBlock(t, genesisHash, 1, time.Now().Unix()+999)
	r, _ := http.Post(hs.URL+"/blocks", "application/json", bytes.NewReader(competing))
	r.Body.Close()

	after := blockCount(t, hs)
	if before != after {
		t.Errorf("main chain changed after fork detection: %d → %d", before, after)
	}
}
