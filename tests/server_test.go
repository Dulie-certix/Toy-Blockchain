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
	bc := blockchain.NewBlockchain()
	kp, err := node.GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	return node.NewServer(bc, kp)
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
	if _, ok := body["blocks"]; !ok {
		t.Error("missing 'blocks' field")
	}
	if _, ok := body["valid"]; !ok {
		t.Error("missing 'valid' field")
	}
	if _, ok := body["pending"]; !ok {
		t.Error("missing 'pending' field")
	}
	if _, ok := body["public_key"]; !ok {
		t.Error("missing 'public_key' field")
	}
}

// GET /blockchain returns 200 with a JSON array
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
	// genesis block must be present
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
	bc := blockchain.NewBlockchain()
	kp, _ := node.GenerateKeyPair()
	srv := node.NewServer(bc, kp)

	// Fund Alice first via FAUCET
	fund := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
	bc.AddTransaction(fund)
	bc.MineBlock()

	// Alice sends to Bob — signed
	senderKP, _ := node.GenerateKeyPair()
	tx := transaction.NewTransaction("Alice", "Bob", 40)
	tx.Sign(senderKP.PrivateKey)

	// Give Alice enough balance under this key — use FAUCET to fund then send signed
	// Since balance is tracked by Sender name, fund Alice and send signed tx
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
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s: expected 405, got %d", tc.method, tc.path, rec.Code)
		}
	}
}
