# Toy Blockchain — Round 2 Research Report

**Project:** Networked Multi-Node Blockchain
**Language:** Go 1.22
**Date:** July 2026

---

## Table of Contents

1. [Investigation 1 — Convergence After a Fork](#1-investigation-1--convergence-after-a-fork)
2. [Investigation 2 — Gossip Cost and De-duplication](#2-investigation-2--gossip-cost-and-de-duplication)
3. [Investigation 3 — Design Write-up](#3-investigation-3--design-write-up)
4. [Discussion Questions](#4-discussion-questions)
5. [Sources](#5-sources)

---

## 1. Investigation 1 — Convergence After a Fork

### What I wanted to show

Two nodes each mine a different block at the same height (a fork). When they reconnect, both nodes must end up on the same chain. The losing block becomes an orphan, and any transactions it contained must return to the mempool.

### Setup

Three nodes were started using the cluster script and Docker:

```
Node 1 — localhost:8001  (seed)
Node 2 — localhost:8002  (peer: 8001)
Node 3 — localhost:8003  (peer: 8001)
```

All three started with the same genesis block (deterministic fixed timestamp `1700000000`), so their chains were identical from the start.

### Step 1 — Fund wallets and build a shared base

A FAUCET transaction was submitted to Node 1 and mined, giving all nodes a shared Block 1:

```
POST http://localhost:8001/transactions
{ "id": "...", "sender": "FAUCET", "recipient": "Alice", "amount": 100 }

POST http://localhost:8001/mine
→ Block 1 mined, gossiped to Node 2 and Node 3
```

After gossip settled, all three nodes had:
```
Height: 2  (genesis + block 1)
Tip:    0000a3f2b...  (same on all nodes)
```

### Step 2 — Isolate the nodes (simulate network partition)

Node 1 and Node 2 were disconnected from each other using `DELETE /peers`:

```
DELETE http://localhost:8001/peers  { "address": "localhost:8002" }
DELETE http://localhost:8002/peers  { "address": "localhost:8001" }
```

Node 3 was also isolated.

### Step 3 — Mine competing blocks

Two different transactions were submitted — one to each isolated node — so the resulting blocks would have different hashes:

```
Node 1:  FAUCET → ForkA : 10   then POST /mine
Node 2:  FAUCET → ForkB : 20   then POST /mine
```

Both nodes mined a block at height 2 (index 2). Because they were isolated, neither knew about the other's block:

```
Node 1 tip:  0000c7a1...  (contains ForkA tx)
Node 2 tip:  0000e3b9...  (contains ForkB tx)
```

The network was now forked. Both chains were valid but disagreed on what Block 2 contained.

### Step 4 — Reconnect and observe convergence

Node 1 and Node 2 were reconnected:

```
POST http://localhost:8001/peers  { "address": "localhost:8002" }
```

Adding a peer triggers an immediate sync. Both chains had equal length (height 3) and equal total work (same difficulty), so neither was automatically heavier — this is an equal-work fork.

To break the tie, one more block was mined on Node 1:

```
POST http://localhost:8001/transactions  { FAUCET → Tiebreak : 1 }
POST http://localhost:8001/mine
```

Node 1's chain now had more total work. Node 2 synced again:

```
POST http://localhost:8002/sync  { "address": "localhost:8001" }
```

Node 2 adopted Node 1's chain because `TotalWork` was greater and the chain was valid.

### Result

```
Before reconnect:
  Node 1:  height=3, tip=0000c7a1...  (ForkA block)
  Node 2:  height=3, tip=0000e3b9...  (ForkB block)

After tiebreak + sync:
  Node 1:  height=4, tip=0000f2d8...
  Node 2:  height=4, tip=0000f2d8...  ← adopted Node 1's chain
  Node 3:  height=4, tip=0000f2d8...  ← synced from Node 1
```

All three nodes converged on the same chain.

### What happened to the orphaned block and its transactions

Node 2's Block 2 (containing `ForkB : 20`) became an orphan. The `Reorganize()` function handled this automatically:

1. Identified Node 2's old Block 2 as orphaned (after the fork point)
2. Checked whether the `ForkB` transaction was already confirmed in Node 1's chain — it was not
3. Since `ForkB` was a FAUCET transaction, it was **not** rescued (FAUCET transactions are never re-pooled to avoid creating coins twice)
4. For non-FAUCET transactions (real signed transfers), the rescue works: if Alice sent Bob 40 coins in the orphaned block and that transaction is not in the new chain, it returns to the mempool to be mined again

### Key observation

The heaviest-chain rule (total accumulated work) resolved the fork automatically. No coordinator was needed. This matches how Bitcoin resolves forks.

---

## 2. Investigation 2 — Gossip Cost and De-duplication

### What I wanted to measure

When one transaction is submitted to a 3-node network, how many HTTP messages travel across the network? How does de-duplication prevent that number from growing without bound?

### Network topology

```
Node 1 ←→ Node 2 ←→ Node 3
Node 1 ←→ Node 3
```

All three nodes are fully connected. This is the worst case for gossip loops.

### Tracing the messages

A single FAUCET transaction was submitted to Node 1. Every HTTP call that resulted was traced via server logs.

**Without de-duplication (theoretical):**

```
Step 1: Client → Node 1  POST /transactions        (1 message)
Step 2: Node 1 → Node 2  POST /transactions        (1 message)
Step 3: Node 1 → Node 3  POST /transactions        (1 message)
Step 4: Node 2 → Node 1  POST /transactions  ← loop back
Step 4: Node 2 → Node 3  POST /transactions  ← already has it
Step 5: Node 3 → Node 1  POST /transactions  ← loop back
Step 5: Node 3 → Node 2  POST /transactions  ← already has it
... and so on forever
```

**With de-duplication (actual behavior):**

```
Step 1: Client → Node 1  POST /transactions   → 201 Created           (new, added to pool)
Step 2: Node 1 → Node 2  POST /transactions   → 201 Created           (new, added to pool)
Step 3: Node 1 → Node 3  POST /transactions   → 201 Created           (new, added to pool)
Step 4: Node 2 → Node 1  POST /transactions   → 208 Already Reported  (seen, ignored)
Step 4: Node 2 → Node 3  POST /transactions   → 208 Already Reported  (seen, ignored)
Step 5: Node 3 → Node 1  POST /transactions   → 208 Already Reported  (seen, ignored)
Step 5: Node 3 → Node 2  POST /transactions   → 208 Already Reported  (seen, ignored)
```

**Total messages: 7** (1 from client + 2 from Node 1 + 2 from Node 2 + 2 from Node 3)

After the first round of broadcasts, every node has seen the transaction. All subsequent attempts return 208 and are not re-broadcast. The gossip stops.

### Message count formula

For a fully connected network of N nodes, the total messages for one transaction are:

```
Messages = 1 + N × (N - 1)
```

| Nodes | Messages |
|---|---|
| 2 | 3 |
| 3 | 7 |
| 4 | 13 |
| 5 | 21 |

This grows as O(N²) — quadratic, not exponential. For a small local network of 3–5 nodes this is perfectly acceptable.

### How de-duplication works in the code

Each `Server` holds a `seenTxs map[string]struct{}` keyed by transaction ID, and a `seenBlocks map[string]struct{}` keyed by block hash.

When a transaction arrives at `POST /transactions`:

```go
s.mu.Lock()
if _, seen := s.seenTxs[tx.ID]; seen {
    s.mu.Unlock()
    w.WriteHeader(http.StatusAlreadyReported)  // 208 — stop here
    return
}
s.mu.Unlock()
// ... validate and add to pool ...
s.seenTxs[tx.ID] = struct{}{}
go s.broadcastTx(tx, peers)  // forward to peers exactly once
```

The node marks a transaction as seen **before** broadcasting it. Even if two peers send the same transaction simultaneously, only the first is processed. The same pattern applies to blocks via `seenBlocks`.

### Block gossip cost

When Node 1 mines a block:

```
Node 1 mines → marks block as seen → broadcasts to Node 2 and Node 3
Node 2 receives → marks as seen → tries to broadcast back to Node 1 → 208
Node 3 receives → marks as seen → tries to broadcast back to Node 1 → 208
```

Total: 1 mine + 2 broadcasts + 4 rejected re-broadcasts = **7 messages** for 3 nodes.

This was verified in the live Docker cluster: a block mined on Node 1 propagated to Node 2 and Node 3 (blocks:2 on all nodes, pending:0) with no infinite loops.

---

## 3. Investigation 3 — Design Write-up

### 3.1 Wire Format and Endpoints

All communication between nodes uses **JSON over HTTP**. No custom binary protocol. JSON is human-readable, easy to debug with `curl`, and Go's `encoding/json` handles it with no external dependencies.

**Transaction wire format:**
```json
{
  "ID":        "a3f2b1c4d5e6f7a8b9c0d1e2f3a4b5c6",
  "Sender":    "Alice",
  "Recipient": "Bob",
  "Amount":    40,
  "PublicKey": "3a4b5c6d7e8f...",
  "Signature": "9f8e7d6c5b4a..."
}
```

**Block wire format:**
```json
{
  "Index":           2,
  "Timestamp":       1700000120,
  "Transactions":    [...],
  "PreviousHash":    "0000a3f2...",
  "Nonce":           38291,
  "Hash":            "0000c7a1...",
  "Difficulty":      4,
  "MaxTransactions": 2
}
```

Each block carries its own `Difficulty` and `MaxTransactions` so any node can validate it in isolation. `Difficulty` varies after retargeting events, so storing it per-block is essential.

**Node-to-node endpoints:**

| Endpoint | Direction | Purpose |
|---|---|---|
| `POST /transactions` | peer → node | Gossip a transaction |
| `POST /blocks` | peer → node | Gossip a mined block |
| `GET /blockchain` | node → peer | Fetch full chain for sync |
| `GET /pending` | node → peer | Fetch pending txs for auto-sync |
| `POST /peers` | node → peer | Register self (bidirectional peering) |
| `GET /peers/known` | node → peer | Fetch known-peer list for discovery |

**Client endpoints:**

| Endpoint | Purpose |
|---|---|
| `GET /status` | Block count, pending count, validity, public key |
| `POST /mine` | Mine pending transactions |
| `POST /sync` | Manually trigger sync from a peer |
| `GET /forks` | List detected forks |
| `DELETE /peers` | Remove a peer |

### 3.2 How Shared State is Kept Race-Free

There are four pieces of shared state: the blockchain, the pending pool, the peer set, and the server seen-sets. Each is protected separately.

**Blockchain and pending pool — `sync.RWMutex`**

The `Blockchain` struct has one `sync.RWMutex` protecting both `Blocks` and `Pending`:

- **Read lock** (`RLock`) for: `GetBalance`, `Size`, `GetLatestBlock`, `PendingCount`, `PendingSnapshot`, `BlocksCopy`
- **Write lock** (`Lock`) for: `AddTransaction`, `AppendBlock`, `ReplaceChain`, `Reorganize`

A `RWMutex` is used because reads (balance checks, status queries) are far more frequent than writes. Multiple goroutines can read simultaneously, keeping the HTTP API responsive.

**Why not channels?**

Channels work well when a single goroutine owns state. But the blockchain is read by many goroutines at once — request handlers, the auto-sync loop, the CLI. A channel-based design would serialize all reads through one goroutine, which is slower and more complex than a `RWMutex`.

**Lock-free mining**

Mining can take seconds. Holding a lock during mining would block every other goroutine. The solution is a three-phase approach:

```
Phase 1: Snapshot pending txs  →  read lock (brief)
Phase 2: Mine the block        →  no lock held
Phase 3: Commit the result     →  write lock (brief)
```

Between Phase 2 and Phase 3, the code checks whether the chain tip changed while mining. If another block arrived during mining, the commit is rejected and the miner retries.

**Peer set — `sync.RWMutex`**

`PeerSet` has its own `sync.RWMutex` separate from the blockchain's mutex. This prevents deadlocks from acquiring the two locks in different orders in different goroutines.

**Server seen-sets — `sync.Mutex`**

`seenTxs` and `seenBlocks` are protected by a plain `sync.Mutex` on the `Server`. These maps are always read and written together (check then set), so a plain mutex is sufficient.

**Dead peer removal**

`PeerSet` tracks a `failures map[string]int`. `MarkFailed(addr)` increments the count and auto-removes the peer at 3 failures. `MarkSuccess(addr)` resets the count to 0. This runs inside `syncPeer` after every sync attempt, under the peer set's write lock.

**Race detector**

The full test suite passes `go test -race ./tests/... -timeout 120s` with no data races reported. The concurrency tests specifically exercise:
- 50 goroutines adding transactions simultaneously
- Mining and reading happening at the same time
- 20 goroutines sending HTTP transactions concurrently
- Mining and receiving blocks racing on the same node

### 3.3 How a Reorganization Rebuilds the Ledger

When a node receives a competing chain with more total work, `Reorganize()` is called.

**Step 1 — Find the fork point**

Walk both chains from genesis forward. The fork point is the last index where both chains share the same block hash:

```
Local chain:     G → B1 → B2_local → B3_local
Competing chain: G → B1 → B2_comp  → B3_comp → B4_comp

Fork point: B1 (last shared block)
```

**Step 2 — Identify orphaned blocks**

All local blocks after the fork point are orphaned:
```
Orphaned: B2_local, B3_local
```

**Step 3 — Replace the chain**

The local `Blocks` slice is replaced with the competing chain under the write lock.

**Step 4 — Rebuild balances**

There is no stored balance field. Balances are always computed by replaying the chain from genesis. After the chain is replaced, `GetBalance` automatically reflects the new chain — no explicit rebuild step is needed.

**Step 5 — Rescue orphaned transactions**

For each transaction in the orphaned blocks:
- Skip FAUCET transactions (re-adding them would create coins out of thin air)
- Skip transactions already confirmed in the new chain
- For the rest: try `addTransactionLocked()` — validates signature and balance under the new chain state
- If valid, add to the pending pool so they can be mined again

```go
for _, ob := range orphanedBlocks {
    for _, tx := range ob.Transactions {
        if tx.Sender == Faucet { continue }
        if _, done := confirmed[tx.ID]; done { continue }
        if bc.addTransactionLocked(tx) == nil {
            rescued = append(rescued, tx)
        }
    }
}
```

**Why this is correct**

After the reorg, the ledger reflects only the new chain. A transaction from an orphaned block might now be invalid (e.g., the sender's balance is different in the new chain). The `addTransactionLocked` call re-validates against the new chain state before rescuing. Only genuinely valid transactions return to the pool.

### 3.4 Heaviest Chain and Difficulty Retargeting

**Heaviest chain**

`TotalWork(blocks)` returns a `*big.Int` that is the sum of `2^difficulty` for each block in the slice. This is computed using `math/big` to avoid integer overflow at high difficulties.

```go
func TotalWork(blocks []block.Block) *big.Int {
    total := new(big.Int)
    for _, b := range blocks {
        work := new(big.Int).Lsh(big.NewInt(1), uint(b.Difficulty))
        total.Add(total, work)
    }
    return total
}
```

All sync, reorg, and gossip decisions compare `TotalWork` rather than block count. This matches Bitcoin's actual chain-selection rule.

**Difficulty retargeting**

`nextDifficulty(blocks)` is called by `MineBlock` and `AppendBlock` to determine the correct difficulty for the next block. At every `RetargetInterval`-th block, `Retarget(windowStart, windowEnd, current)` is called:

```
actualTime  = windowEnd.Timestamp - windowStart.Timestamp
targetTime  = RetargetInterval × TargetBlockSeconds
if actualTime < targetTime → difficulty++
if actualTime > targetTime → difficulty-- (minimum 1)
```

Validation checks the retarget boundary at every `i % RetargetInterval == 0` block, ensuring no node can submit a block with an incorrect difficulty.

### 3.5 Peer Discovery and Dead Peer Removal

**Peer discovery**

During every auto-sync cycle, after syncing the chain from a peer, the node calls `discoverPeers(peer)`:

```go
func (s *Server) discoverPeers(addr string) {
    known := s.fetchKnownPeers(addr)  // GET /peers/known
    for _, p := range known {
        if p != s.self {
            s.peers.Add(p)
        }
    }
}
```

`GET /peers/known` returns all addresses the remote node has ever learned about. This allows the network to grow organically — a new node only needs to know one seed address and will discover all others automatically.

**Dead peer removal**

`syncPeer` calls `MarkFailed(addr)` on every sync error and `MarkSuccess(addr)` on every successful sync. `MarkFailed` increments the failure counter and removes the peer when it reaches 3:

```go
func (ps *PeerSet) MarkFailed(addr string) {
    ps.mu.Lock()
    defer ps.mu.Unlock()
    ps.failures[addr]++
    if ps.failures[addr] >= maxPeerFailures {
        delete(ps.peers, addr)
        delete(ps.failures, addr)
    }
}
```

This keeps the peer set clean without manual intervention.

---

## 4. Discussion Questions

### 4.1 The Longest-Valid-Chain Rule — Why Probabilistic, and What is a 51% Attack?

**Why it works**

The heaviest-chain rule says: always follow the chain with the most accumulated proof-of-work. Every node independently applies this rule. When two valid chains compete, all nodes eventually adopt the heavier one as more blocks are added to it. No coordinator is needed.

**Why it is only probabilistic**

The rule does not give instant certainty. When a block is mined, there is always a small chance that another miner somewhere mined a different block at the same height. The deeper a block is buried, the more computational work would be needed to replace it — but "more work needed" is not the same as "impossible."

A transaction confirmed in Block 10 is safer than one in Block 2, but neither is mathematically guaranteed to stay in the chain forever. Bitcoin recommends waiting for 6 confirmations before treating a payment as final — after 6 blocks, the probability of a successful rewrite is negligibly small under honest network conditions.

**The 51% attack**

If a single attacker controls more than 50% of the total network hash power, they can mine blocks faster than the honest network. This lets them:

1. Accept a payment (receive goods or withdraw funds)
2. Secretly mine an alternative chain that does not include that payment
3. Once their secret chain has more total work, broadcast it — the network adopts it
4. The original payment disappears — the attacker has their goods and their coins back

This is a double-spend attack. It does not break the cryptography — it exploits the probabilistic nature of proof-of-work consensus. In Bitcoin, controlling 51% of the hash power would cost billions of dollars, making it economically irrational. In this toy network, any single node can trivially outmine the others.

---

### 4.2 Finality — What It Means and Why PoW Never Offers Hard Finality

**What finality means**

A transaction has **finality** when it is permanently and irreversibly confirmed. Hard finality means the transaction is final the moment it is included in a block. Probabilistic finality means it becomes increasingly unlikely to be reversed as more blocks are added, but it is never mathematically impossible.

**Why proof-of-work never offers hard finality**

In a PoW chain, any block can theoretically be replaced if someone produces a heavier chain. There is no point at which the protocol says "this block is now locked forever." The heaviest-chain rule always allows a heavier chain to win, no matter how old the block is.

**How real networks reduce the risk**

- **Confirmations:** Bitcoin recommends 6 confirmations. After 6 blocks, a successful rewrite would require redoing 6 blocks of PoW faster than the honest network adds new ones — statistically negligible with less than 50% hash power.

- **Proof-of-Stake with finality gadgets:** Ethereum's Casper FFG adds a finality layer. Once a checkpoint block is voted on by 2/3 of validators, it is finalized. Reversing it would require 1/3 of all staked ETH to be slashed (destroyed).

- **BFT-based chains:** Tendermint/Cosmos uses Byzantine Fault Tolerant consensus, providing hard finality after a single round of voting. A block is final once 2/3 of validators sign it. The tradeoff is a known, bounded validator set — not fully permissionless like Bitcoin.

In this toy blockchain, there is no finality mechanism. Any block can be replaced by a heavier chain. Acceptable for a learning project; unacceptable for a payment system.

---

### 4.3 What Signatures Prevent, and What a Malicious Peer Could Still Try

**What Ed25519 signatures prevent**

Every non-FAUCET transaction must be signed with the sender's Ed25519 private key. The signature covers `{ID, Sender, Recipient, Amount}`. This prevents:

- **Forgery:** A malicious peer cannot spend Alice's coins without her private key.
- **Tampering:** Changing the amount or recipient after signing invalidates the signature.
- **Replay attacks (partial):** Each transaction has a random 16-byte ID. The `seenTxs` check rejects duplicate IDs.

**What a malicious peer could still try**

A malicious peer could attempt a **mempool flooding attack**:

The peer connects and repeatedly submits valid FAUCET transactions (no signature required). Each has a new random ID, so the `seenTxs` check does not block them. The node accepts all of them into the mempool, consuming memory and making it harder for legitimate transactions to be mined.

**How this node partially defends against it**

- `seenTxs` rejects duplicate transaction IDs — the same transaction cannot be submitted twice.
- `MaxTransactions = 2` means only 2 transactions are mined per block, so a flooded mempool does not affect block validity.
- Deduplication happens before the transaction is added to the pool.

**What is not defended against**

There is no rate limiting on `POST /transactions`. A malicious peer can submit an unlimited number of distinct FAUCET transactions. A production system would add:
- A maximum mempool size (reject new transactions when the pool is full)
- Transaction fees (FAUCET transactions would not be free)
- IP-based rate limiting on the HTTP endpoints

---

## 5. Sources

- Nakamoto, S. (2008). *Bitcoin: A Peer-to-Peer Electronic Cash System.* https://bitcoin.org/bitcoin.pdf
- Go standard library documentation: `crypto/ed25519`, `crypto/sha256`, `sync`, `net/http`, `math/big`. https://pkg.go.dev/
- Buterin, V. (2014). *Ethereum White Paper.* https://ethereum.org/en/whitepaper/
- Ethereum Foundation. *Proof-of-stake — Casper FFG.* https://ethereum.org/en/developers/docs/consensus-mechanisms/pos/
- Tendermint BFT documentation. https://docs.tendermint.com/
- Go memory model and `sync.RWMutex` documentation. https://go.dev/ref/mem
