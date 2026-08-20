package node

import (
	"errors"
	"sort"
	"sync"
)

const maxPeerFailures = 5

type PeerSet struct {
	selfAddr string
	mu       sync.RWMutex
	peers    map[string]struct{}
	failures map[string]int
}

func NewPeerSet(selfAddr string) *PeerSet {
	return &PeerSet{
		selfAddr: selfAddr,
		peers:    make(map[string]struct{}),
		failures: make(map[string]int),
	}
}

func (ps *PeerSet) Add(addr string) error {
	if addr == ps.selfAddr {
		return errors.New("cannot add self as peer")
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if _, exists := ps.peers[addr]; exists {
		return errors.New("duplicate peer: " + addr)
	}
	ps.peers[addr] = struct{}{}
	ps.failures[addr] = 0
	return nil
}

func (ps *PeerSet) Remove(addr string) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	delete(ps.peers, addr)
	delete(ps.failures, addr)
}

// MarkFailed increments the failure counter for addr.
// If the counter reaches maxPeerFailures the peer is removed automatically.
func (ps *PeerSet) MarkFailed(addr string) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if _, exists := ps.peers[addr]; !exists {
		return
	}
	ps.failures[addr]++
	if ps.failures[addr] >= maxPeerFailures {
		delete(ps.peers, addr)
		delete(ps.failures, addr)
	}
}

// MarkSuccess resets the failure counter for addr after a successful contact.
func (ps *PeerSet) MarkSuccess(addr string) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if _, exists := ps.peers[addr]; exists {
		ps.failures[addr] = 0
	}
}

func (ps *PeerSet) List() []string {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	list := make([]string, 0, len(ps.peers))
	for addr := range ps.peers {
		list = append(list, addr)
	}
	sort.Strings(list)
	return list
}
