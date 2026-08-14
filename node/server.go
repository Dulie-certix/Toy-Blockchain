package node

import (
	"encoding/json"
	"net/http"
	"sync"
	"toy-blockchain/blockchain"
	"toy-blockchain/transaction"
	"toy-blockchain/validation"
)

type Server struct {
	bc  *blockchain.Blockchain
	kp  KeyPair
	mu  sync.RWMutex
	mux *http.ServeMux
}

func NewServer(bc *blockchain.Blockchain, kp KeyPair) *Server {
	s := &Server{bc: bc, kp: kp}
	s.mux = http.NewServeMux()
	s.mux.HandleFunc("/status", s.handleStatus)
	s.mux.HandleFunc("/blockchain", s.handleBlockchain)
	s.mux.HandleFunc("/transactions", s.handleTransactions)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) Start(addr string) error {
	return http.ListenAndServe(addr, s)
}

// GET /status
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.RLock()
	size := s.bc.Size()
	pending := len(s.bc.Pending)
	valid, _ := validation.IsValid(s.bc)
	s.mu.RUnlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"blocks":     size,
		"pending":    pending,
		"valid":      valid,
		"public_key": s.kp.PublicKey,
	})
}

// GET /blockchain
func (s *Server) handleBlockchain(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.RLock()
	blocks := s.bc.Blocks
	s.mu.RUnlock()

	writeJSON(w, http.StatusOK, blocks)
}

// POST /transactions
func (s *Server) handleTransactions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var tx transaction.Transaction
	if err := json.NewDecoder(r.Body).Decode(&tx); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	s.mu.Lock()
	err := s.bc.AddTransaction(tx)
	s.mu.Unlock()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": tx.ID})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
