package node

import "sync"

// Fork records a detected fork — two valid blocks competing at the same height.
type Fork struct {
	Height       int    `json:"height"`
	LocalHash    string `json:"local_hash"`
	IncomingHash string `json:"incoming_hash"`
	PrevHash     string `json:"prev_hash"`
}

// ForkSet accumulates detected forks. It never drops entries — resolution
// is handled by Sub Task 10 (chain reorganization).
type ForkSet struct {
	mu    sync.RWMutex
	forks []Fork
}

func NewForkSet() *ForkSet {
	return &ForkSet{}
}

// Record adds a fork entry. Duplicate (same LocalHash + IncomingHash) is silently ignored.
func (fs *ForkSet) Record(f Fork) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	for _, existing := range fs.forks {
		if existing.LocalHash == f.LocalHash && existing.IncomingHash == f.IncomingHash {
			return
		}
	}
	fs.forks = append(fs.forks, f)
}

// List returns a snapshot of all recorded forks.
func (fs *ForkSet) List() []Fork {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	out := make([]Fork, len(fs.forks))
	copy(out, fs.forks)
	return out
}

// Count returns the number of recorded forks.
func (fs *ForkSet) Count() int {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	return len(fs.forks)
}
