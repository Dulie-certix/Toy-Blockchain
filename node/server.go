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
	bc    *blockchain.Blockchain
	kp    KeyPair
	peers *PeerSet
	mu    sync.RWMutex
	mux   *http.ServeMux
}

func NewServer(bc *blockchain.Blockchain, kp KeyPair, peers *PeerSet) *Server {
	s := &Server{bc: bc, kp: kp, peers: peers}
	s.mux = http.NewServeMux()
	s.mux.HandleFunc("/status", s.handleStatus)
	s.mux.HandleFunc("/blockchain", s.handleBlockchain)
	s.mux.HandleFunc("/transactions", s.handleTransactions)
	s.mux.HandleFunc("/peers", s.handlePeers)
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

// GET /peers        — list peers
// POST /peers       — add peer    {"address":"host:port"}
// DELETE /peers     — remove peer {"address":"host:port"}
func (s *Server) handlePeers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"peers": s.peers.List()})

	case http.MethodPost:
		var body struct {
			Address string `json:"address"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Address == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "address required"})
			return
		}
		if err := s.peers.Add(body.Address); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{"address": body.Address})

	case http.MethodDelete:
		var body struct {
			Address string `json:"address"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Address == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "address required"})
			return
		}
		s.peers.Remove(body.Address)
		w.WriteHeader(http.StatusNoContent)

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
