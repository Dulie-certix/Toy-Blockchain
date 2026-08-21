package node

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
	"toy-blockchain/block"
	"toy-blockchain/blockchain"
	"toy-blockchain/storage"
	"toy-blockchain/transaction"
	"toy-blockchain/validation"
)

type Server struct {
	bc          *blockchain.Blockchain
	kp          KeyPair
	peers       *PeerSet
	forks       *ForkSet
	dataFile    string
	mempoolFile string
	selfAddr    string

	// mu protects only seenTxs and seenBlocks.
	// blockchain state is protected by blockchain's own internal mutex.
	mu         sync.Mutex
	seenTxs    map[string]struct{}
	seenBlocks map[string]struct{}

	mux *http.ServeMux
}

func NewServer(bc *blockchain.Blockchain, kp KeyPair, peers *PeerSet, dataFile string, mempoolFile string, syncInterval time.Duration) *Server {
	s := &Server{
		bc:          bc,
		kp:          kp,
		peers:       peers,
		forks:       NewForkSet(),
		dataFile:    dataFile,
		mempoolFile: mempoolFile,
		selfAddr:    peers.selfAddr,
		seenTxs:     make(map[string]struct{}),
		seenBlocks:  make(map[string]struct{}),
	}
	s.mux = http.NewServeMux()
	s.mux.HandleFunc("/status", s.handleStatus)
	s.mux.HandleFunc("/blockchain", s.handleBlockchain)
	s.mux.HandleFunc("/transactions", s.handleTransactions)
	s.mux.HandleFunc("/blocks", s.handleBlocks)
	s.mux.HandleFunc("/mine", s.handleMine)
	s.mux.HandleFunc("/sync", s.handleSync)
	s.mux.HandleFunc("/forks", s.handleForks)
	s.mux.HandleFunc("/peers", s.handlePeers)
	s.mux.HandleFunc("/peers/known", s.handlePeersKnown)
	s.mux.HandleFunc("/pending", s.handlePending)
	if syncInterval > 0 {
		go s.autoSyncLoop(syncInterval)
	}
	return s
}

// autoSyncLoop periodically pulls the longest valid chain AND pending txs from every peer.
func (s *Server) autoSyncLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		for _, peer := range s.peers.List() {
			s.syncPeer(peer)
		}
	}
}

// syncPeer syncs chain and pending txs from a single peer.
// Calls MarkFailed on network errors and MarkSuccess on a clean contact.
func (s *Server) syncPeer(peer string) {
	// 1. Chain sync — adopt if heavier (more cumulative work) and valid.
	incoming, err := fetchChain(peer)
	if err != nil {
		s.peers.MarkFailed(peer)
		log.Printf("[peer-health] %s unreachable (%v)\n", peer, err)
		return
	}
	s.peers.MarkSuccess(peer)

	if blockchain.TotalWork(incoming).Cmp(s.bc.ChainWork()) > 0 {
		candidate := &blockchain.Blockchain{}
		candidate.SetBlocks(incoming)
		if valid, _ := validation.IsValid(candidate); valid {
			s.bc.ReplaceChain(incoming)
			s.mu.Lock()
			for _, b := range incoming {
				s.seenBlocks[b.Hash] = struct{}{}
			}
			s.mu.Unlock()
			s.autoSave()
			log.Printf("[auto-sync] chain adopted from %s (%d blocks)\n", peer, len(incoming))
		}
	}

	// 2. Peer discovery — learn new peers from this peer.
	go s.discoverPeers(peer)

	// 3. Pending tx sync — pull txs we haven't seen yet.
	peerTxs, err := fetchPending(peer)
	if err != nil {
		return
	}
	s.mu.Lock()
	unseen := make([]transaction.Transaction, 0)
	for _, tx := range peerTxs {
		if _, seen := s.seenTxs[tx.ID]; !seen {
			unseen = append(unseen, tx)
		}
	}
	s.mu.Unlock()

	for _, tx := range unseen {
		if err := s.bc.AddTransaction(tx); err != nil {
			continue
		}
		s.mu.Lock()
		s.seenTxs[tx.ID] = struct{}{}
		s.mu.Unlock()
		log.Printf("[auto-sync] pulled pending tx %s from %s\n", tx.ID[:8], peer)
	}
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
	// blockchain methods are individually safe; no server lock needed here.
	size := s.bc.Size()
	pending := s.bc.PendingCount()
	valid, _ := validation.IsValid(s.bc)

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
	writeJSON(w, http.StatusOK, s.bc.BlocksCopy())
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
	if _, seen := s.seenTxs[tx.ID]; seen {
		s.mu.Unlock()
		w.WriteHeader(http.StatusAlreadyReported)
		return
	}
	s.mu.Unlock()

	// AddTransaction acquires blockchain's own lock internally.
	if err := s.bc.AddTransaction(tx); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	s.mu.Lock()
	s.seenTxs[tx.ID] = struct{}{}
	peers := s.peers.List()
	s.mu.Unlock()

	go s.broadcastTx(tx, peers)

	writeJSON(w, http.StatusCreated, map[string]string{"id": tx.ID})
}

// POST /mine — mine pending transactions and broadcast the new block to peers.
// Mining runs outside any lock; only the seen-set update is locked.
func (s *Server) handleMine(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// MineBlock internally: snapshots pending (read lock), mines without lock,
	// then commits (write lock). No server lock needed.
	result, err := s.bc.MineBlock()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	minedBlock := s.bc.GetLatestBlock()

	s.mu.Lock()
	s.seenBlocks[minedBlock.Hash] = struct{}{}
	peers := s.peers.List()
	s.mu.Unlock()

	go s.broadcastBlock(minedBlock, peers)
	s.autoSave()

	writeJSON(w, http.StatusCreated, map[string]any{
		"index":    minedBlock.Index,
		"hash":     minedBlock.Hash,
		"nonce":    result.Nonce,
		"attempts": result.Attempts,
		"elapsed":  result.Elapsed.String(),
	})
}

// POST /blocks — receive a gossiped block from a peer.
func (s *Server) handleBlocks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var b block.Block
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}

	s.mu.Lock()
	if _, seen := s.seenBlocks[b.Hash]; seen {
		s.mu.Unlock()
		w.WriteHeader(http.StatusAlreadyReported)
		return
	}
	s.mu.Unlock()

	// AppendBlock acquires blockchain's write lock internally.
	err := s.bc.AppendBlock(b)
	if err != nil {
		// Fork detection: incoming block is individually valid but does not
		// extend our tip — check if its PreviousHash matches any block we hold.
		if fork, detected := s.detectFork(b); detected {
			s.forks.Record(fork)

			competing := s.buildCompetingChain(b)
			if competing != nil {
				candidate := &blockchain.Blockchain{}
				candidate.SetBlocks(competing)
				if valid, _ := validation.IsValid(candidate); valid {
					result, reorgErr := s.bc.Reorganize(competing)
					if reorgErr == nil {
						s.mu.Lock()
						for _, nb := range competing {
							s.seenBlocks[nb.Hash] = struct{}{}
						}
						peers := s.peers.List()
						s.mu.Unlock()

						go s.broadcastBlock(b, peers)
						s.autoSave()
						writeJSON(w, http.StatusOK, map[string]any{
							"status":   "reorg",
							"orphaned": len(result.OrphanedBlocks),
							"rescued":  len(result.RescuedTransactions),
						})
						return
					}
				}
			}

			writeJSON(w, http.StatusConflict, map[string]any{
				"error":    "fork detected",
				"height":   fork.Height,
				"local":    fork.LocalHash,
				"incoming": fork.IncomingHash,
			})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	s.mu.Lock()
	s.seenBlocks[b.Hash] = struct{}{}
	peers := s.peers.List()
	s.mu.Unlock()

	go s.broadcastBlock(b, peers)
	s.autoSave()

	writeJSON(w, http.StatusCreated, map[string]any{
		"index": b.Index,
		"hash":  b.Hash,
	})
}

// detectFork checks whether the incoming block forks off a block we already hold.
func (s *Server) detectFork(incoming block.Block) (Fork, bool) {
	if incoming.Hash != incoming.CalculateHash() {
		return Fork{}, false
	}
	blocks := s.bc.BlocksCopy()
	for _, b := range blocks {
		if b.Hash == incoming.PreviousHash {
			localHash := ""
			if local, ok := s.bc.GetBlock(incoming.Index); ok {
				localHash = local.Hash
			}
			return Fork{
				Height:       incoming.Index,
				LocalHash:    localHash,
				IncomingHash: incoming.Hash,
				PrevHash:     incoming.PreviousHash,
			}, true
		}
	}
	return Fork{}, false
}

// buildCompetingChain constructs a candidate chain consisting of our blocks up
// to and including the fork point, followed by the incoming block.
func (s *Server) buildCompetingChain(incoming block.Block) []block.Block {
	blocks := s.bc.BlocksCopy()
	for i, b := range blocks {
		if b.Hash == incoming.PreviousHash {
			prefix := make([]block.Block, i+1)
			copy(prefix, blocks[:i+1])
			return append(prefix, incoming)
		}
	}
	return nil
}

// GET /pending — return current pending transaction pool
func (s *Server) handlePending(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, s.bc.PendingSnapshot())
}

// GET /forks — return all detected forks
func (s *Server) handleForks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"forks": s.forks.List()})
}

// broadcastTx fans the transaction out to all known peers, fire-and-forget.
func (s *Server) broadcastTx(tx transaction.Transaction, peers []string) {
	data, err := json.Marshal(tx)
	if err != nil {
		return
	}
	for _, addr := range peers {
		go func(peer string) {
			resp, err := http.Post("http://"+peer+"/transactions", "application/json", bytes.NewReader(data))
			if err == nil {
				resp.Body.Close()
			}
		}(addr)
	}
}

// broadcastBlock fans the block out to all known peers, fire-and-forget.
func (s *Server) broadcastBlock(b block.Block, peers []string) {
	data, err := json.Marshal(b)
	if err != nil {
		return
	}
	for _, addr := range peers {
		go func(peer string) {
			resp, err := http.Post("http://"+peer+"/blocks", "application/json", bytes.NewReader(data))
			if err == nil {
				resp.Body.Close()
			}
		}(addr)
	}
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
		// Immediately sync from the newly added peer.
		go s.syncPeer(body.Address)
		// Register ourselves back on the remote peer (bidirectional).
		if s.selfAddr != "" {
			go s.registerSelfOn(body.Address)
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

// POST /sync — fetch a peer's chain and replace ours if it has more cumulative work
func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Address string `json:"address"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Address == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "address required"})
		return
	}

	incoming, err := fetchChain(body.Address)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "could not fetch chain: " + err.Error()})
		return
	}

	if blockchain.TotalWork(incoming).Cmp(s.bc.ChainWork()) <= 0 {
		writeJSON(w, http.StatusOK, map[string]string{"status": "already up to date"})
		return
	}

	candidate := &blockchain.Blockchain{}
	candidate.SetBlocks(incoming)
	if valid, idx := validation.IsValid(candidate); !valid {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": fmt.Sprintf("incoming chain invalid at block %d", idx),
		})
		return
	}

	s.bc.ReplaceChain(incoming)
	s.mu.Lock()
	for _, b := range incoming {
		s.seenBlocks[b.Hash] = struct{}{}
	}
	s.mu.Unlock()
	s.autoSave()

	writeJSON(w, http.StatusOK, map[string]any{
		"status": "synced",
		"blocks": len(incoming),
	})
}

// fetchChain fetches the full blockchain from a peer via GET /blockchain.
func fetchChain(addr string) ([]block.Block, error) {
	resp, err := http.Get("http://" + addr + "/blockchain")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("peer returned status " + resp.Status)
	}
	var blocks []block.Block
	if err := json.NewDecoder(resp.Body).Decode(&blocks); err != nil {
		return nil, err
	}
	return blocks, nil
}

// fetchPending fetches the pending transaction pool from a peer via GET /pending.
func fetchPending(addr string) ([]transaction.Transaction, error) {
	resp, err := http.Get("http://" + addr + "/pending")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("peer returned status " + resp.Status)
	}
	var txs []transaction.Transaction
	if err := json.NewDecoder(resp.Body).Decode(&txs); err != nil {
		return nil, err
	}
	return txs, nil
}

// registerSelfOn tells a remote peer to add us to their peer list.
func (s *Server) registerSelfOn(peer string) {
	if s.selfAddr == "" {
		return
	}
	self := normalizeSelfAddr(s.selfAddr)
	data, _ := json.Marshal(map[string]string{"address": self})
	resp, err := http.Post("http://"+peer+"/peers", "application/json", bytes.NewReader(data))
	if err == nil {
		resp.Body.Close()
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// autoSave persists the chain and mempool to disk; logs a warning on failure.
func (s *Server) autoSave() {
	if s.dataFile != "" {
		if err := storage.SaveBlockchain(s.bc, s.dataFile); err != nil {
			log.Printf("[save] chain warning: %v\n", err)
		}
	}
	if s.mempoolFile != "" {
		if err := storage.SaveMempool(s.bc, s.mempoolFile); err != nil {
			log.Printf("[save] mempool warning: %v\n", err)
		}
	}
}

// StartupSync fetches the heaviest valid chain from all known peers and adopts it.
func (s *Server) StartupSync() {
	var bestChain []block.Block
	for _, peer := range s.peers.List() {
		incoming, err := fetchChain(peer)
		if err != nil {
			continue
		}
		if blockchain.TotalWork(incoming).Cmp(blockchain.TotalWork(bestChain)) > 0 {
			candidate := &blockchain.Blockchain{}
			candidate.SetBlocks(incoming)
			if valid, _ := validation.IsValid(candidate); valid {
				bestChain = incoming
			}
		}
	}
	if len(bestChain) > 0 {
		s.bc.ReplaceChain(bestChain)
		s.mu.Lock()
		for _, b := range bestChain {
			s.seenBlocks[b.Hash] = struct{}{}
		}
		s.mu.Unlock()
		s.autoSave()
		log.Printf("[startup-sync] adopted chain (%d blocks) from peers\n", len(bestChain))
	}
}

// ── CLI-callable methods ──────────────────────────────────────────────────────

func (s *Server) ListPeers() []string { return s.peers.List() }
func (s *Server) AddPeer(addr string) error {
	if err := s.peers.Add(addr); err != nil {
		return err
	}
	go s.syncPeer(addr)
	if s.selfAddr != "" {
		go s.registerSelfOn(addr)
	}
	return nil
}
func (s *Server) RemovePeer(addr string)    { s.peers.Remove(addr) }
func (s *Server) ListForks() []Fork         { return s.forks.List() }

// BroadcastLatestBlock gossips the current tip block to all known peers.
func (s *Server) BroadcastLatestBlock() {
	b := s.bc.GetLatestBlock()
	s.mu.Lock()
	s.seenBlocks[b.Hash] = struct{}{}
	peers := s.peers.List()
	s.mu.Unlock()
	go s.broadcastBlock(b, peers)
}

// SyncFrom fetches the chain from addr and replaces ours if it has more cumulative work.
func (s *Server) SyncFrom(addr string) (status string, blocks int, err error) {
	incoming, err := fetchChain(addr)
	if err != nil {
		return "", 0, err
	}
	if blockchain.TotalWork(incoming).Cmp(s.bc.ChainWork()) <= 0 {
		return "already up to date", s.bc.Size(), nil
	}
	candidate := &blockchain.Blockchain{}
	candidate.SetBlocks(incoming)
	if valid, idx := validation.IsValid(candidate); !valid {
		return "", 0, fmt.Errorf("incoming chain invalid at block %d", idx)
	}
	s.bc.ReplaceChain(incoming)
	s.mu.Lock()
	for _, b := range incoming {
		s.seenBlocks[b.Hash] = struct{}{}
	}
	s.mu.Unlock()
	return "synced", len(incoming), nil
}

// discoverPeers fetches the peer list from a known peer and adds any new ones.
func (s *Server) discoverPeers(peer string) {
	known, err := fetchKnownPeers(peer)
	if err != nil {
		return
	}
	self := normalizeSelfAddr(s.selfAddr)
	for _, addr := range known {
		// Skip self and any address that was already removed (still in failures map).
		if addr == self || addr == s.selfAddr || s.peers.IsRemoved(addr) {
			continue
		}
		if err := s.peers.Add(addr); err != nil {
			continue // duplicate — skip silently
		}
		log.Printf("[peer-discovery] learned new peer %s from %s\n", addr, peer)
		go s.syncPeer(addr)
		if s.selfAddr != "" {
			go s.registerSelfOn(addr)
		}
	}
}

func normalizeSelfAddr(addr string) string {
	if len(addr) > 0 && addr[0] == ':' {
		return "localhost" + addr
	}
	return addr
}

// GET /peers/known — return all known peers (used for peer discovery)
func (s *Server) handlePeersKnown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"peers": s.peers.List()})
}

// fetchKnownPeers fetches the peer list from a peer via GET /peers/known.
func fetchKnownPeers(addr string) ([]string, error) {
	resp, err := http.Get("http://" + addr + "/peers/known")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("peer returned status " + resp.Status)
	}
	var body struct {
		Peers []string `json:"peers"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	return body.Peers, nil
}
