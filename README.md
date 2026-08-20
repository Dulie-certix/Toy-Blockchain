# Toy Blockchain

A command-line blockchain ledger simulator with peer-to-peer networking, written in Go.

## Requirements

- Go 1.22 or later
- Docker Desktop (optional, for containerised multi-node cluster)

## Build & Run

```bash
# Build
go build -o toy-blockchain .

# Run (single node, no networking)
./toy-blockchain

# Run with HTTP API on port 8001
./toy-blockchain --http-port 8001

# Run a second node and sync from the first
./toy-blockchain --http-port 8002 --peers localhost:8001
```

Or run directly without building:

```bash
go run main.go --http-port 8001
```

## Run Tests

```bash
go test -race ./tests/... -timeout 120s
```

## Start a 3-Node Local Cluster

```bash
# Windows — builds binary, opens node2/node3 headless in new windows, runs node1 interactive
start-cluster.bat
```

## Run with Docker

```bash
# Build images and start 3 nodes (detached)
docker compose up --build -d

# Check status of all nodes
curl http://localhost:8001/status
curl http://localhost:8002/status
curl http://localhost:8003/status

# Stop and remove containers
docker compose down
```

## CLI Flags

| Flag              | Default                        | Description                                           |
|-------------------|--------------------------------|-------------------------------------------------------|
| `--http-port`     | _(disabled)_                   | HTTP API port. Required for networking                |
| `--data-file`     | `ledger.json`                  | Path to chain data file (auto `ledger-<port>.json`)   |
| `--identity-file` | `identity-<port>.json`         | Path to node Ed25519 key file                         |
| `--wallets-file`  | `wallets.json`                 | Path to wallets file (auto `wallets-<port>.json`)     |
| `--peers`         | _(none)_                       | Comma-separated peer addresses to connect on startup  |
| `--sync-interval` | `10`                           | Auto-sync interval in seconds (`0` = disabled)        |
| `--no-cli`        | `false`                        | Skip interactive CLI (headless mode for Docker/scripts) |

## Project Structure

```
toy-blockchain/
├── block/          # Block struct and SHA-256 hash calculation
├── blockchain/     # Chain management, balance tracking, transaction validation, reorg
├── cli/            # Command-line interface (menu, input, flow)
├── ledger/         # Print chain and balances
├── mining/         # Proof-of-work mining (difficulty, nonce search, retargeting)
├── node/           # HTTP API server, peer management, fork detection, identity (Ed25519)
├── storage/        # Atomic save/load chain and mempool to JSON
├── tests/          # Test suite (11 files)
├── transaction/    # Transaction struct, Ed25519 signing and verification
├── utils/          # SHA-256 hash utility
├── validation/     # Chain validation (8 invariants)
├── wallet/         # Ed25519 wallet creation and persistent wallet store
├── Dockerfile
├── docker-compose.yml
├── start-cluster.bat
└── main.go
```

## CLI Menu

```
1.  Wallets         ► (sub-menu)
2.  Send Transaction
3.  Show Pending (Mempool)
4.  Mine Block
5.  Print Ledger
6.  Validate Blockchain
7.  Show Block by Index
8.  Show Block Count
9.  Network         ► (sub-menu)
10. Save Blockchain
11. Exit
```

### Wallets Sub-menu

```
1. Create Wallet       — generates an Ed25519 key pair and saves it
2. List Wallets        — shows all wallets with public key and balance
3. Show Wallet Balance — shows balance for a single wallet
0. Back
```

### Network Sub-menu

```
1. List Peers          — shows all connected peer addresses
2. Add Peer            — connects to a peer and immediately syncs
3. Remove Peer         — disconnects a peer
4. Sync from Peer      — manually pull the heaviest valid chain from a peer
5. Show Forks          — lists all detected chain forks
0. Back
```

## HTTP API

All endpoints are available when `--http-port` is set.

| Method   | Endpoint          | Description                                                        |
|----------|-------------------|--------------------------------------------------------------------|
| `GET`    | `/status`         | Node status: block count, pending count, validity, public key      |
| `GET`    | `/blockchain`     | Full chain as JSON array                                           |
| `GET`    | `/pending`        | Current mempool (pending transactions)                             |
| `POST`   | `/transactions`   | Submit a signed transaction `{id, sender, recipient, amount, public_key, signature}` |
| `POST`   | `/mine`           | Mine all pending transactions into a new block                     |
| `POST`   | `/blocks`         | Receive a gossiped block from a peer                               |
| `POST`   | `/sync`           | Sync chain from a peer `{"address":"host:port"}`                   |
| `GET`    | `/peers`          | List connected peers                                               |
| `POST`   | `/peers`          | Add a peer `{"address":"host:port"}`                               |
| `DELETE` | `/peers`          | Remove a peer `{"address":"host:port"}`                            |
| `GET`    | `/peers/known`    | List all peers this node has ever learned about (peer discovery)   |
| `GET`    | `/forks`          | List all detected chain forks                                      |

A Postman collection (`Toy-Blockchain.postman_collection.json`) is included for easy API testing.

## Example Session

```bash
# Terminal 1 — start node A
./toy-blockchain --http-port 8001

# Terminal 2 — start node B, sync from A
./toy-blockchain --http-port 8002 --peers localhost:8001
```

```
# In node A CLI:

# 1. Create a wallet for Alice
> Choose 1 (Wallets) → 1 (Create Wallet)
  Wallet name: Alice

# 2. Fund Alice via FAUCET
> Choose 2 (Send Transaction)
  Sender: FAUCET
  Recipient: Alice
  Amount: 100

# 3. Mine the block
> Choose 4 (Mine Block)
  Block mined!  Nonce: 38291 | Attempts: 38292 | Time: 1.2s

# 4. Alice sends to Bob
> Choose 2 (Send Transaction)
  Sender: Alice
  Recipient: Bob
  Amount: 40

# 5. Mine again
> Choose 4 (Mine Block)

# 6. Check balances
> Choose 1 (Wallets) → 2 (List Wallets)
  Alice  : 60
  Bob    : 40
```

## Transaction Signing

All non-FAUCET transactions must be signed with the sender's Ed25519 private key:

- The CLI signs automatically when the sender's wallet exists in the wallet store.
- The API accepts pre-signed transactions with `public_key` and `signature` fields.
- Signature covers: `{id, sender, recipient, amount}` serialised as JSON.

## Networking & Gossip

- When a new transaction is submitted via `/transactions`, it is broadcast to all known peers.
- When a block is mined via `/mine` or the CLI, it is broadcast to all known peers.
- When a peer is added, the node immediately syncs from it and registers itself back (bidirectional peering).
- Auto-sync runs every `--sync-interval` seconds, pulling the heaviest valid chain and unseen pending transactions from all peers.
- Peer discovery: during every sync, the node fetches the remote peer's known-peer list and connects to any new addresses.
- Dead peer removal: a peer is automatically removed after 3 consecutive sync failures.

## Fork Detection & Chain Reorganization

- When a gossiped block does not extend the local tip but links to an earlier block, a fork is recorded.
- If the competing chain has more total work (heaviest chain), a chain reorganization is performed automatically.
- Orphaned transactions (from the replaced chain) are rescued back into the mempool if still valid.
- All detected forks are visible via `GET /forks` or the CLI Network → Show Forks menu.

## Heaviest Chain Rule

Chain selection uses **total accumulated work** rather than block count. Each block contributes `2^difficulty` units of work. This means a chain with fewer but harder blocks can outweigh a longer chain mined at lower difficulty — matching Bitcoin's actual chain-selection rule.

## Difficulty Retargeting

Configured in `mining/miningConfig.go`:

```go
const Difficulty          = 4   // initial leading zeros required
const MaxTransactions     = 2   // max transactions per block
const RetargetInterval    = 10  // retarget every N blocks
const TargetBlockSeconds  = 30  // target time between blocks
```

Every 10 blocks the difficulty is automatically adjusted:
- If the last 10 blocks were mined faster than 30 s/block → difficulty increases by 1
- If slower → difficulty decreases by 1 (minimum 1)

## Validation Invariants

`validation.IsValid` checks 8 invariants on every block (index 1 onwards):

1. Hash integrity — stored hash matches recalculated hash
2. Chain linkage — `PreviousHash` matches the prior block's hash
3. Proof-of-Work — hash starts with the block's own `Difficulty` leading zeros
4. Settings immutability — `MaxTransactions` matches genesis
5. Sequential index — `Index == prev.Index + 1`
6. Timestamp order — `Timestamp > prev.Timestamp`
7. Max transactions per block — `len(Transactions) <= MaxTransactions`
8. Ledger replay — no overspend; all non-FAUCET transactions have valid Ed25519 signatures

## Node Identity

Each networked node has a persistent Ed25519 key pair stored in `identity-<port>.json`. The public key is exposed via `GET /status`. Keys are generated automatically on first run.

## Mempool Persistence

Pending transactions are saved to `mempool-<port>.json` on every auto-save cycle and loaded on startup. Each transaction is re-validated against the current chain state on load — invalid transactions are silently discarded.

## Data Files (per node)

| File                    | Contents                        |
|-------------------------|---------------------------------|
| `ledger-<port>.json`    | Persisted blockchain            |
| `wallets-<port>.json`   | Wallet key pairs                |
| `identity-<port>.json`  | Node Ed25519 identity key pair  |
| `mempool-<port>.json`   | Persisted pending transactions  |

## Design Decisions

- `int64` amounts — avoids floating-point rounding errors that would corrupt a ledger
- Deterministic genesis — fixed timestamp constant so every fresh chain starts from the same root hash
- JSON serialisation for hashing — `json.Marshal` adds field separators, preventing hash collisions from string concatenation
- FAUCET sender — reserved name that bypasses the balance check, acting as a coinbase mechanism to introduce initial funds
- Pending pool (mempool) — transactions queue in `Blockchain.Pending` and are only committed when a block is mined
- Atomic save — writes to `<file>.tmp` first, then renames, so a crash mid-write never corrupts the saved file
- Lock-free mining — `MineBlock` snapshots state under a read lock, mines without holding any lock, then commits under a write lock
- Seen-set deduplication — `seenTxs` and `seenBlocks` maps prevent re-broadcasting already-propagated messages
- Heaviest chain (`math/big`) — `TotalWork` sums `2^difficulty` per block; used in all sync, reorg, and gossip decisions
- Difficulty retargeting — every `RetargetInterval` blocks, difficulty adjusts to hit `TargetBlockSeconds`
- Peer discovery — nodes learn new peers from their peers' known-peer lists during every sync
- Dead peer removal — 3 consecutive failures auto-remove a peer from the set

## Known Limitations

- No transaction fees or coinbase rewards
- No IP-based rate limiting on the HTTP API (mempool can be flooded with FAUCET transactions)
- Equal-length, equal-work fork tie-breaking requires one additional mined block to resolve
- Nonce space is `int64`; exhaustion is impossible at difficulty 4 but not handled explicitly
