package wallet

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"sync"
)

// Wallet holds a user's name and their Ed25519 key pair.
type Wallet struct {
	Name       string
	PublicKey  ed25519.PublicKey
	PrivateKey ed25519.PrivateKey
}

// walletJSON is the on-disk representation.
type walletJSON struct {
	Name       string `json:"name"`
	PublicKey  string `json:"public_key"`
	PrivateKey string `json:"private_key"`
}

// WalletStore manages a collection of wallets persisted to a JSON file.
type WalletStore struct {
	mu      sync.RWMutex
	path    string
	wallets map[string]*Wallet // keyed by Name
}

// NewWalletStore loads wallets from path (creates empty store if file missing).
func NewWalletStore(path string) (*WalletStore, error) {
	ws := &WalletStore{
		path:    path,
		wallets: make(map[string]*Wallet),
	}
	if err := ws.load(); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return ws, nil
}

// Create generates a new wallet for name and persists it.
// Returns an error if the name already exists.
func (ws *WalletStore) Create(name string) (*Wallet, error) {
	if name == "" {
		return nil, errors.New("wallet name cannot be empty")
	}
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if _, exists := ws.wallets[name]; exists {
		return nil, errors.New("wallet already exists: " + name)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	w := &Wallet{Name: name, PublicKey: pub, PrivateKey: priv}
	ws.wallets[name] = w
	return w, ws.saveLocked()
}

// Get returns the wallet for name, or an error if not found.
func (ws *WalletStore) Get(name string) (*Wallet, error) {
	ws.mu.RLock()
	defer ws.mu.RUnlock()
	w, ok := ws.wallets[name]
	if !ok {
		return nil, errors.New("wallet not found: " + name)
	}
	return w, nil
}

// List returns all wallet names sorted alphabetically.
func (ws *WalletStore) List() []string {
	ws.mu.RLock()
	defer ws.mu.RUnlock()
	names := make([]string, 0, len(ws.wallets))
	for n := range ws.wallets {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// PublicKeyHex returns the hex-encoded public key for name.
func (w *Wallet) PublicKeyHex() string {
	return hex.EncodeToString(w.PublicKey)
}

// load reads wallets from disk. Called once at startup.
func (ws *WalletStore) load() error {
	data, err := os.ReadFile(ws.path)
	if err != nil {
		return err
	}
	var list []walletJSON
	if err := json.Unmarshal(data, &list); err != nil {
		return errors.New("wallets file corrupt: " + err.Error())
	}
	for _, raw := range list {
		pub, err := hex.DecodeString(raw.PublicKey)
		if err != nil || len(pub) != ed25519.PublicKeySize {
			return errors.New("invalid public key for wallet: " + raw.Name)
		}
		priv, err := hex.DecodeString(raw.PrivateKey)
		if err != nil || len(priv) != ed25519.PrivateKeySize {
			return errors.New("invalid private key for wallet: " + raw.Name)
		}
		ws.wallets[raw.Name] = &Wallet{
			Name:       raw.Name,
			PublicKey:  ed25519.PublicKey(pub),
			PrivateKey: ed25519.PrivateKey(priv),
		}
	}
	return nil
}

// saveLocked writes all wallets to disk atomically. Caller must hold ws.mu.Lock.
func (ws *WalletStore) saveLocked() error {
	list := make([]walletJSON, 0, len(ws.wallets))
	for _, w := range ws.wallets {
		list = append(list, walletJSON{
			Name:       w.Name,
			PublicKey:  hex.EncodeToString(w.PublicKey),
			PrivateKey: hex.EncodeToString(w.PrivateKey),
		})
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := ws.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, ws.path)
}
