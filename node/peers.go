package node

import (
	"errors"
	"sort"
	"sync"
)

type PeerSet struct {
	selfAddr string
	mu       sync.RWMutex
	peers    map[string]struct{}
}

func NewPeerSet(selfAddr string) *PeerSet {
	return &PeerSet{
		selfAddr: selfAddr,
		peers:    make(map[string]struct{}),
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
	return nil
}

func (ps *PeerSet) Remove(addr string) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	delete(ps.peers, addr)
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
