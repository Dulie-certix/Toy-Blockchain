# Toy Blockchain — Project Report

---

## Table of Contents

1. [Project Overview](#1-project-overview)
2. [Project Structure](#2-project-structure)
3. [How It Works — Core Concepts](#3-how-it-works--core-concepts)
4. [Module-by-Module Explanation](#4-module-by-module-explanation)
   - 4.1 [block](#41-block)
   - 4.2 [blockchain](#42-blockchain)
   - 4.3 [transaction](#43-transaction)
   - 4.4 [mining](#44-mining)
   - 4.5 [validation](#45-validation)
   - 4.6 [wallet](#46-wallet)
   - 4.7 [node](#47-node)
   - 4.8 [storage](#48-storage)
   - 4.9 [ledger](#49-ledger)
   - 4.10 [cli](#410-cli)
5. [HTTP API Reference](#5-http-api-reference)
6. [Networking & Gossip](#6-networking--gossip)
7. [Fork Detection & Chain Reorganization](#7-fork-detection--chain-reorganization)
8. [Security & Validation](#8-security--validation)
9. [Concurrency Design](#9-concurrency-design)
10. [Data Files](#10-data-files)
11. [Test Suite](#11-test-suite)
12. [How to Run](#12-how-to-run)
13. [Design Decisions](#13-design-decisions)
14. [Known Limitations](#14-known-limitations)

---

## 1. Project Overview

**Toy Blockchain** is a command-line blockchain simulator written in **Go (version 1.22)**. It demonstrates how a real blockchain works — including blocks, transactions, mining, wallets, peer-to-peer networking, and chain synchronization.

### What it can do

- Create and manage a blockchain with a deterministic genesis block
- Add transactions to a mempool (pending pool) and persist it across restarts
- Mine new blocks using Proof-of-Work (SHA-256) with automatic difficulty retargeting
- Validate the entire chain against 8 invariants
- Create Ed25519 wallets and sign transactions
- Run an HTTP API server so multiple nodes can talk to each other
- Gossip new transactions and blocks to all connected peers
- Detect chain forks and automatically reorganize to the **heaviest** valid chain
- Discover new peers automatically during sync
- Remove dead peers after 3 consecutive failures
- Save and load the chain and mempool from JSON files
- Run headless (no interactive CLI) for Docker and scripted deployments

---

## 2. Project Structure

```
toy-blockchain/
├── block/          — Block data structure and SHA-256 hash calculation
├── blockchain/     — Chain management, balances, mempool, mining, reorg, TotalWork
├── cli/            — Interactive command-line menu
├── ledger/         — Print the chain and balances to the screen
├── mining/         — Proof-of-Work algorithm, difficulty settings, retargeting
├── node/           — HTTP server, peer management, fork detection, node identity
├── storage/        — Save and load chain and mempool to/from JSON files
├── tests/          — All automated tests (11 files)
├── transaction/    — Transaction struct, signing, and verification
├── validation/     — Chain validation (8 invariants, variable difficulty)
├── wallet/         — Wallet creation and persistent wallet store
├── Dockerfile      — Multi-stage Docker build
├── docker-compose.yml — 3-node cluster definition
├── start-cluster.bat  — Windows cluster launcher
└── main.go         — Entry point, flag parsing, startup
```

---

## 3. How It Works — Core Concepts

### Blockchain

A blockchain is a list of blocks. Each block contains a list of transactions, the hash of the previous block, a nonce used for mining, and a SHA-256 hash of all its contents. Because each block contains the previous block's hash, changing any old block breaks all blocks after it — making the chain tamper-evident.

### Proof-of-Work Mining

To add a new block, the miner must find a nonce such that the block's SHA-256 hash starts with a required number of leading zeros (the difficulty). This requires many attempts and real CPU time, making history expensive to rewrite.

### Difficulty Retargeting

Every `RetargetInterval` (10) blocks, the difficulty is automatically adjusted to target `TargetBlockSeconds` (30 seconds) per block:
- Last 10 blocks mined faster than 30 s/block → difficulty increases by 1
- Last 10 blocks mined slower → difficulty decreases by 1 (minimum 1)

### Heaviest Chain Rule

Chain selection uses **total accumulated work** rather than block count. Each block contributes `2^difficulty` units of work (computed with `math/big`). A chain with fewer but harder blocks can outweigh a longer chain mined at lower difficulty — matching Bitcoin's actual chain-selection rule.

### Transactions

Every non-FAUCET transaction must be signed with the sender's Ed25519 private key. The signature covers `{ID, Sender, Recipient, Amount}`. If any field is changed after signing, the transaction is rejected.

### FAUCET

`FAUCET` is a reserved sender name that bypasses the balance check, acting as a coinbase to introduce initial funds into the system.

### Mempool

Transactions queue in a pending pool (mempool) and are only committed when a block is mined. The mempool is persisted to `mempool-<port>.json` and reloaded on startup, with each transaction re-validated against the current chain state.

---

## 4. Module-by-Module Explanation

### 4.1 `block`

**File:** `block/block.go`

Defines the `Block` struct and hash calculation.

```
Block {
    Index           — position in the chain (0 = genesis)
    Timestamp       — Unix time when the block was created
    Transactions    — list of transactions in this block
    PreviousHash    — hash of the block before this one
    Nonce           — number adjusted during mining
    Hash            — SHA-256 hash of all the above fields
    Difficulty      — leading zeros required for this block's PoW
    MaxTransactions — max transactions allowed per block
}
```

Each block stores its own `Difficulty` so it can be validated in isolation. The genesis block uses a fixed timestamp (`1700000000`) so every fresh chain starts from the same root hash.

---

### 4.2 `blockchain`

**File:** `blockchain/blockchain.go`

Core chain management. Key responsibilities:

| Method | What it does |
|---|---|
| `NewBlockchain` | Creates a new chain with a genesis block |
| `AddTransaction` | Validates and adds a transaction to the mempool |
| `MineBlock` | Mines a new block using `nextDifficulty()` for retargeting |
| `AppendBlock` | Adds a block received from a peer, validates difficulty |
| `GetBalance` | Replays the chain to calculate a user's balance |
| `Reorganize` | Replaces the chain if the candidate has more total work |
| `ReplaceChain` | Directly replaces the chain (used during sync) |
| `TotalWork` | Returns `*big.Int` sum of `2^difficulty` for each block |
| `ChainWork` | Returns `TotalWork` for the current chain |
| `nextDifficulty` | Computes the correct difficulty for the next block |

**Balance calculation:** Balances are never stored — they are always replayed from the chain, so they are always correct.

**Thread safety:** All public methods use a `sync.RWMutex`. Reads use `RLock`; writes use `Lock`.

---

### 4.3 `transaction`

**File:** `transaction/transaction.go`

```
Transaction {
    ID        — random 16-byte hex ID
    Sender    — name of the sender (or "FAUCET")
    Recipient — name of the recipient
    Amount    — int64 amount (no floating point)
    PublicKey — sender's Ed25519 public key (hex)
    Signature — Ed25519 signature (hex)
}
```

`int64` amounts avoid floating-point rounding errors. The signature covers `{ID, Sender, Recipient, Amount}` serialized as JSON.

---

### 4.4 `mining`

**Files:** `mining/mining.go`, `mining/miningConfig.go`

**Configuration:**
```go
const Difficulty         = 4   // initial leading zeros required
const MaxTransactions    = 2   // max transactions per block
const RetargetInterval   = 10  // retarget every N blocks
const TargetBlockSeconds = 30  // target time between blocks
```

**How mining works:** Increment nonce from 0 until the hash starts with the required zeros. Returns `MineResult{Nonce, Attempts, Elapsed, Hash}`.

**Retargeting:** `Retarget(windowStart, windowEnd, current)` computes the new difficulty based on the actual time taken for the last `RetargetInterval` blocks.

**Lock-free mining:** Takes a snapshot under a read lock, mines with no lock held, commits under a write lock. If the chain tip changed while mining, the commit is rejected and the caller retries.

---

### 4.5 `validation`

**File:** `validation/validation.go`

Checks whether an entire blockchain is valid. Returns `(true, -1)` if valid, or `(false, blockIndex)` at the first failing block.

**The 8 validation rules:**

| # | Rule | What is checked |
|---|---|---|
| 1 | Hash integrity | Stored hash matches recalculated hash |
| 2 | Chain linkage | `PreviousHash` matches the prior block's hash |
| 3 | Proof-of-Work | Hash starts with `cur.Difficulty` leading zeros |
| 4 | Settings immutability | `MaxTransactions` matches genesis |
| 5 | Sequential index | `Index == previous.Index + 1` |
| 6 | Timestamp order | `Timestamp > previous.Timestamp` |
| 7 | Max transactions | `len(Transactions) <= MaxTransactions` |
| 8 | Ledger replay | No overspend; all non-FAUCET transactions have valid signatures |

Difficulty is validated per-block (each block's own `Difficulty` field), and retarget boundaries are checked at every `RetargetInterval`-th block.

---

### 4.6 `wallet`

**File:** `wallet/wallet.go`

Manages user wallets. Each wallet is an Ed25519 key pair with a human-readable name. `WalletStore` supports `Create`, `Get`, and `List`. All saves are atomic (write to `.tmp`, then rename).

---

### 4.7 `node`

**Files:** `node/server.go`, `node/peers.go`, `node/forks.go`, `node/identity.go`

#### `server.go` — HTTP API Server

The `Server` struct holds the blockchain, key pair, peer set, fork set, `seenTxs` map, `seenBlocks` map, data file path, and mempool file path.

`NewServer(bc, kp, peers, dataFile, mempoolFile, syncInterval)` — 6 arguments.

Key behaviors:
- `syncPeer` uses `TotalWork` comparison (heaviest chain wins), calls `MarkFailed`/`MarkSuccess` on the peer, and calls `discoverPeers` after every successful sync.
- `discoverPeers` fetches `GET /peers/known` from each peer and connects to any new addresses.
- `autoSave` saves both the chain and the mempool on every cycle.
- `handlePeersKnown` serves `GET /peers/known` — returns all addresses this node has ever learned about.

#### `peers.go` — Peer Management

`PeerSet` is a thread-safe set of peer addresses with a `failures map[string]int`.

| Method | Behavior |
|---|---|
| `Add(addr)` | Adds peer; ignores self and duplicates |
| `Remove(addr)` | Removes peer and clears its failure count |
| `MarkFailed(addr)` | Increments failure count; auto-removes at 3 failures |
| `MarkSuccess(addr)` | Resets failure count to 0 |
| `List()` | Returns a sorted copy of all peer addresses |

Dead peer removal: after 3 consecutive sync failures, the peer is automatically removed from the set.

#### `forks.go` — Fork Tracking

`ForkSet` records all detected chain forks. Each `Fork` entry stores `Height`, `LocalHash`, `IncomingHash`, and `PrevHash`. Duplicate forks (same local + incoming hash) are silently ignored.

#### `identity.go` — Node Identity

Each networked node has a persistent Ed25519 key pair in `identity-<port>.json`. Generated automatically on first run.

---

### 4.8 `storage`

**Files:** `storage/fileSave.go`, `storage/fileLoad.go`

| Function | What it does |
|---|---|
| `SaveBlockchain` | Atomically saves the chain to JSON |
| `SaveMempool` | Atomically saves `bc.PendingSnapshot()` to JSON |
| `LoadBlockchain` | Reads and reconstructs the chain from JSON |
| `LoadMempool` | Reads pending txs, re-validates each against current chain state, discards invalid ones |

All saves write to `<filename>.tmp` first, then rename — a crash mid-write never corrupts the saved file.

---

### 4.9 `ledger`

**File:** `ledger/ledger.go`

- `PrintLedger` — prints every block with its transactions
- `PrintBalances` — replays the chain and prints each user's balance
- `Balances` — returns `map[string]int64` of all balances

---

### 4.10 `cli`

**Files:** `cli/cliMenu.go`, `cli/cliStart.go`, `cli/cliInput.go`

`Start(bc, dataFile, ws, srv, noCLI bool)` — when `noCLI=true`, calls `select{}` to block forever while the HTTP server goroutine keeps running (used for Docker and headless script nodes).

**Main menu:**

| Option | Action |
|---|---|
| 1. Wallets | Opens wallet sub-menu |
| 2. Send Transaction | Creates and signs a transaction, adds to mempool |
| 3. Show Pending | Lists all transactions in the mempool |
| 4. Mine Block | Mines a block and broadcasts it to peers |
| 5. Print Ledger | Shows all blocks and transactions |
| 6. Validate Blockchain | Runs all 8 validation checks |
| 7. Show Block by Index | Shows details of a specific block |
| 8. Show Block Count | Shows total number of blocks |
| 9. Network | Opens network sub-menu |
| 10. Save Blockchain | Saves the chain to disk |
| 11. Exit | Saves and exits |

---

## 5. HTTP API Reference

All endpoints are available when `--http-port` is set.

| Method | Endpoint | Description |
|---|---|---|
| `GET` | `/status` | Node info: block count, pending count, validity, public key |
| `GET` | `/blockchain` | Full chain as a JSON array |
| `GET` | `/pending` | Current mempool |
| `POST` | `/transactions` | Submit a transaction |
| `POST` | `/mine` | Mine pending transactions into a new block |
| `POST` | `/blocks` | Receive a gossiped block from a peer |
| `POST` | `/sync` | Sync chain from a peer `{"address":"host:port"}` |
| `GET` | `/peers` | List connected peers |
| `POST` | `/peers` | Add a peer `{"address":"host:port"}` |
| `DELETE` | `/peers` | Remove a peer `{"address":"host:port"}` |
| `GET` | `/peers/known` | List all peers ever learned (peer discovery) |
| `GET` | `/forks` | List all detected chain forks |

### HTTP Status Codes

| Code | Meaning |
|---|---|
| 200 OK | Request succeeded |
| 201 Created | Transaction or block accepted |
| 204 No Content | Peer removed successfully |
| 208 Already Reported | Transaction or block already seen (duplicate) |
| 400 Bad Request | Invalid input or validation failed |
| 405 Method Not Allowed | Wrong HTTP method |
| 409 Conflict | Fork detected |

---

## 6. Networking & Gossip

### How nodes connect

When a peer is added:
1. The node immediately syncs the chain from that peer (heaviest chain wins)
2. The node registers itself back on the remote peer (bidirectional peering)

### Transaction gossip

`POST /transactions` → validate → add to mempool → broadcast to all peers in background goroutines. Seen-set deduplication (HTTP 208) stops gossip loops.

### Block gossip

`POST /mine` or CLI mine → add to local chain → broadcast to all peers via `POST /blocks`. Receiving nodes check the seen-set, append the block, re-broadcast, and auto-save.

### Auto-sync

Every `--sync-interval` seconds (default 10):
1. Fetch full chain from every peer; adopt if it has more total work and is valid
2. Pull unseen pending transactions from peers
3. Fetch `GET /peers/known` from each peer and connect to any new addresses (peer discovery)
4. Call `MarkFailed` or `MarkSuccess` on each peer; auto-remove after 3 consecutive failures

### Deduplication

`seenTxs` and `seenBlocks` maps prevent the same message from being re-broadcast. A node marks a message as seen before broadcasting it, so concurrent arrivals of the same message are handled safely.

---

## 7. Fork Detection & Chain Reorganization

### Fork detection

When a node receives a block via `POST /blocks` that does not extend its current tip but links to an earlier block, a fork is recorded in `ForkSet` and HTTP 409 is returned.

### Chain reorganization

When a fork is detected, the node builds a candidate chain and compares `TotalWork`:
- If the candidate has more total work and is valid → `Reorganize()` is called
- Otherwise the local chain is kept

**What `Reorganize()` does:**
1. Finds the fork point (last block both chains share)
2. Identifies orphaned blocks (local blocks after the fork point)
3. Replaces the local chain with the candidate chain
4. Rescues orphaned transactions back into the mempool if still valid under the new chain state
5. FAUCET transactions are never rescued (would create coins twice)

### Heaviest chain rule

`TotalWork` sums `2^difficulty` per block using `math/big`. A chain with fewer but harder blocks can outweigh a longer chain mined at lower difficulty. This is used in all sync, reorg, and gossip decisions.

---

## 8. Security & Validation

### Ed25519 Signatures

Every non-FAUCET transaction must be signed with the sender's Ed25519 private key. The signature covers `{ID, Sender, Recipient, Amount}`. Changing any field after signing invalidates the signature.

### Validation at each step

| Where | What is checked |
|---|---|
| `AddTransaction` | Positive amount, valid signature, sufficient balance, no duplicate ID |
| `AppendBlock` | Hash integrity, PoW prefix, correct difficulty, linkage to tip, sequential index, timestamp order, max transactions |
| `validation.IsValid` | All 8 invariants on the full chain |
| `POST /sync` | Full chain validation before replacing local chain |
| `Reorganize` | Full chain validation of candidate before replacing |
| `LoadMempool` | Each pending tx re-validated against current chain state on startup |

### Tamper detection

Changing any block in the middle of the chain breaks the hash of every block after it. `validation.IsValid` catches this immediately.

---

## 9. Concurrency Design

### Blockchain mutex

`Blockchain` uses a `sync.RWMutex`:
- **Read lock** for: `GetBalance`, `Size`, `GetLatestBlock`, `PendingCount`, `PendingSnapshot`, `BlocksCopy`
- **Write lock** for: `AddTransaction`, `AppendBlock`, `ReplaceChain`, `Reorganize`

### Lock-free mining

1. Snapshot pending transactions under a **read lock** (brief)
2. Mine the block with **no lock held** (can take seconds)
3. Commit the result under a **write lock** (brief)

If the chain tip changed while mining, the commit is rejected and the miner retries. This keeps the HTTP API fully responsive during mining.

### Server mutex

`Server` has its own `sync.Mutex` protecting only `seenTxs` and `seenBlocks`. Kept separate from the blockchain mutex to avoid deadlocks.

### Peer set mutex

`PeerSet` has its own `sync.RWMutex` separate from both the blockchain and server mutexes.

### Race detector

The full test suite passes `go test -race ./tests/... -timeout 120s` with no data races reported.

---

## 10. Data Files

Each node running with `--http-port` gets its own set of files:

| File | Contents |
|---|---|
| `ledger-<port>.json` | The full blockchain |
| `wallets-<port>.json` | All wallet key pairs |
| `identity-<port>.json` | The node's Ed25519 identity key pair |
| `mempool-<port>.json` | Persisted pending transactions |

Without `--http-port`, the files are `ledger.json` and `wallets.json`. All files are written atomically.

---

## 11. Test Suite

**Location:** `tests/`
**Run with:** `go test -race ./tests/... -timeout 120s`

The test suite has **11 test files** covering every part of the system.

| File | What it tests |
|---|---|
| `blockchain_test.go` | Hash determinism, mining target, chain validity, overspend, signing |
| `block_gossip_test.go` | Block propagation, deduplication, no-loop, multi-peer, invalid block rejection |
| `gossip_test.go` | Transaction propagation, deduplication, no-loop, invalid tx not propagated |
| `sync_test.go` | Basic sync, already-up-to-date, invalid chain rejection, seen-set update |
| `fork_test.go` | Fork detection (409), fork response body, no duplicate forks, invalid block not a fork |
| `reorg_test.go` | Chain replacement, short chain rejection, orphan identification, tx rescue, FAUCET not rescued, ledger rebuild |
| `peers_test.go` | Add peer, duplicate peer, self-peer, remove peer, sorted list, list is a copy |
| `server_test.go` | All HTTP endpoints: status, blockchain, transactions, mine, peers, wrong methods |
| `identity_test.go` | Key generation, uniqueness, save/load round-trip, corrupt file handling |
| `concurrency_test.go` | 50 concurrent transactions, concurrent mine+read, 20 concurrent HTTP requests, mine vs receive race |
| `e2e_test.go` | 3 real nodes: tx propagation, block gossip, node restart+sync, fork+convergence |

All test files use the 6-argument `NewServer(bc, kp, peers, dataFile, mempoolFile, syncInterval)` signature.

---

## 12. How to Run

### Requirements

- Go 1.22 or later
- Docker Desktop (optional)

### Single node

```bash
go build -o toy-blockchain .
./toy-blockchain --http-port 8001
```

### Two-node session

```bash
# Terminal 1
./toy-blockchain --http-port 8001

# Terminal 2
./toy-blockchain --http-port 8002 --peers localhost:8001
```

### 3-node local cluster (Windows)

```bash
start-cluster.bat
```

Builds the binary, starts node2 and node3 headless (`--no-cli`) in separate windows, runs node1 interactive in the current window.

### Docker cluster

```bash
docker compose up --build -d
curl http://localhost:8001/status
curl http://localhost:8002/status
curl http://localhost:8003/status
docker compose down
```

### All CLI flags

| Flag | Default | Description |
|---|---|---|
| `--http-port` | (disabled) | HTTP API port. Required for networking |
| `--data-file` | `ledger.json` | Path to chain data file |
| `--identity-file` | `identity-<port>.json` | Path to node identity key file |
| `--wallets-file` | `wallets.json` | Path to wallets file |
| `--peers` | (none) | Comma-separated peer addresses to connect on startup |
| `--sync-interval` | `10` | Auto-sync interval in seconds (0 = disabled) |
| `--no-cli` | `false` | Skip interactive CLI (headless mode) |

---

## 13. Design Decisions

| Decision | Reason |
|---|---|
| `int64` for amounts | Avoids floating-point rounding errors |
| Fixed genesis timestamp | Every fresh chain starts from the same root hash |
| JSON serialization for hashing | Prevents hash collisions from string concatenation |
| FAUCET sender | Reserved name bypassing balance checks; acts as coinbase |
| Mempool persistence | Pending transactions survive node restarts |
| Atomic file save | Write to `.tmp` then rename; crash-safe |
| Lock-free mining | Mines without holding any lock; HTTP API stays responsive |
| Seen-set deduplication | Prevents gossip loops in fully-connected networks |
| Heaviest chain (`math/big`) | `TotalWork` = sum of `2^difficulty`; matches Bitcoin's chain-selection rule |
| Difficulty retargeting | Every 10 blocks, adjusts to target 30 s/block |
| Peer discovery | Nodes learn new peers from their peers' known-peer lists during every sync |
| Dead peer removal | 3 consecutive failures auto-remove a peer |
| `--no-cli` flag | Enables headless operation for Docker and scripted deployments |
| Bidirectional peering | Adding a peer registers the local node back on the remote peer |

---

## 14. Known Limitations

- No transaction fees or coinbase rewards
- No IP-based rate limiting on the HTTP API (mempool can be flooded with FAUCET transactions)
- Equal-length, equal-work fork tie-breaking requires one additional mined block to resolve
- Nonce space is `int64`; exhaustion is impossible at difficulty 4 but not handled explicitly
