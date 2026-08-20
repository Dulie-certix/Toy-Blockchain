package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"toy-blockchain/blockchain"
	"toy-blockchain/node"
	"toy-blockchain/transaction"
)

func newTestServer(t *testing.T) *node.Server {
	t.Helper()
	bc := blockchain.NewBlockchain(3, 0)
	kp, err := node.GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	peers := node.NewPeerSet(":9999")
	return node.NewServer(bc, kp, peers, "", "", 0)
}

// GET /status returns 200 with expected fields
func TestStatusOK(t *testing.T) {
	srv := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/status", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, field := range []string{"blocks", "valid", "pending", "public_key"} {
		if _, ok := body[field]; !ok {
			t.Errorf("missing %q field", field)
		}
	}
}

// GET /blockchain returns 200 with a JSON array containing genesis
func TestGetBlockchainOK(t *testing.T) {
	srv := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/blockchain", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var blocks []any
	if err := json.NewDecoder(rec.Body).Decode(&blocks); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(blocks) < 1 {
		t.Error("expected at least 1 block (genesis)")
	}
}

// POST /transactions with a valid FAUCET transaction returns 201
func TestPostFaucetTransactionCreated(t *testing.T) {
	srv := newTestServer(t)
	tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	body, _ := json.Marshal(tx)

	req := httptest.NewRequest(http.MethodPost, "/transactions", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d — body: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp["id"] != tx.ID {
		t.Errorf("expected id %s, got %s", tx.ID, resp["id"])
	}
}

// POST /transactions with a valid signed transaction returns 201
func TestPostSignedTransactionCreated(t *testing.T) {
	bc := blockchain.NewBlockchain(3, 0)
	kp, _ := node.GenerateKeyPair()
	peers := node.NewPeerSet(":9999")
	srv := node.NewServer(bc, kp, peers, "", "", 0)

	fund := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	bc.AddTransaction(fund)
	bc.MineBlock()

	senderKP, _ := node.GenerateKeyPair()
	tx := transaction.NewTransaction("Alice", "Bob", 40)
	tx.Sign(senderKP.PrivateKey)

	body, _ := json.Marshal(tx)
	req := httptest.NewRequest(http.MethodPost, "/transactions", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d — body: %s", rec.Code, rec.Body.String())
	}
}

// POST /transactions with malformed JSON returns 400
func TestPostTransactionBadJSON(t *testing.T) {
	srv := newTestServer(t)
	req := httptest.NewRequest(http.MethodPost, "/transactions", bytes.NewBufferString("{bad json"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

// POST /transactions with unsigned non-FAUCET transaction returns 400
func TestPostUnsignedTransactionRejected(t *testing.T) {
	srv := newTestServer(t)
	tx := transaction.NewTransaction("Alice", "Bob", 50)
	body, _ := json.Marshal(tx)

	req := httptest.NewRequest(http.MethodPost, "/transactions", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

// Wrong HTTP method returns 405
func TestWrongMethodReturns405(t *testing.T) {
	srv := newTestServer(t)
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/status"},
		{http.MethodPost, "/blockchain"},
		{http.MethodGet, "/transactions"},
		{http.MethodPut, "/peers"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s: expected 405, got %d", tc.method, tc.path, rec.Code)
		}
	}
}

// GET /peers returns 200 with empty list initially
func TestGetPeersEmpty(t *testing.T) {
	srv := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/peers", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	peers, ok := body["peers"].([]any)
	if !ok {
		t.Fatal("expected 'peers' array")
	}
	if len(peers) != 0 {
		t.Errorf("expected empty peer list, got %d", len(peers))
	}
}

// POST /peers adds a peer and GET /peers returns it
func TestAddAndListPeer(t *testing.T) {
	srv := newTestServer(t)

	body, _ := json.Marshal(map[string]string{"address": "localhost:8081"})
	req := httptest.NewRequest(http.MethodPost, "/peers", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d — body: %s", rec.Code, rec.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodGet, "/peers", nil)
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)

	var resp map[string]any
	json.NewDecoder(rec2.Body).Decode(&resp)
	peers := resp["peers"].([]any)
	if len(peers) != 1 || peers[0].(string) != "localhost:8081" {
		t.Errorf("unexpected peer list: %v", peers)
	}
}

// POST /peers with duplicate address returns 400
func TestAddDuplicatePeerRejected(t *testing.T) {
	srv := newTestServer(t)
	body, _ := json.Marshal(map[string]string{"address": "localhost:8081"})

	for i, wantCode := range []int{http.StatusCreated, http.StatusBadRequest} {
		req := httptest.NewRequest(http.MethodPost, "/peers", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != wantCode {
			t.Errorf("attempt %d: expected %d, got %d", i+1, wantCode, rec.Code)
		}
	}
}

// DELETE /peers removes a peer
func TestRemovePeer(t *testing.T) {
	srv := newTestServer(t)

	add, _ := json.Marshal(map[string]string{"address": "localhost:8082"})
	srv.ServeHTTP(httptest.NewRecorder(),
		func() *http.Request {
			r := httptest.NewRequest(http.MethodPost, "/peers", bytes.NewReader(add))
			r.Header.Set("Content-Type", "application/json")
			return r
		}())

	del, _ := json.Marshal(map[string]string{"address": "localhost:8082"})
	req := httptest.NewRequest(http.MethodDelete, "/peers", bytes.NewReader(del))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/peers", nil)
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	var resp map[string]any
	json.NewDecoder(rec2.Body).Decode(&resp)
	peers := resp["peers"].([]any)
	if len(peers) != 0 {
		t.Errorf("expected empty list after remove, got %v", peers)
	}
}
