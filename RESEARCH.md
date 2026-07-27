# Toy Blockchain — Research Report

**Author:** Dulie (Sathsarani)  
**Date:** 2025-07-20

---

## 1. How the Blockchain Works

A blockchain is a linked list of blocks where each block contains:
- A list of transactions
- The hash of the previous block
- A nonce found by proof-of-work mining

Because each block's hash depends on its contents **and** the previous block's hash, changing any block invalidates every block after it. This makes the chain tamper-evident.

---

## 2. Tamper Demonstration

### Setup

A two-block chain was created:

```
Block 0 (Genesis)
  Hash: 7b945ad4...

Block 1
  FAUCET -> Alice : 100
  Hash: 000a3f2b...

Block 2
  Alice -> Bob : 40
  Hash: 000c91e7...
```

### Tamper: Edit Block 1 amount in ledger.json

The amount in Block 1 was changed from `100` to `9999` directly in `ledger.json`.

**Before tamper:**
```json
{ "Sender": "FAUCET", "Recipient": "Alice", "Amount": 100 }
```

**After tamper:**
```json
{ "Sender": "FAUCET", "Recipient": "Alice", "Amount": 9999 }
```

### Result

Running `Validate Chain` (option 5) reported:

```
Blockchain is INVALID at block 1.
```

The stored hash of Block 1 (`000a3f2b...`) no longer matched the recalculated hash of the tampered block. Validation caught the attack immediately.

### Why it works

To make the tampered chain appear valid, an attacker would need to:
1. Recalculate a valid PoW hash for Block 1 (find a new nonce)
2. Recalculate a valid PoW hash for every block after it

With difficulty 3, each block takes thousands of attempts. With difficulty 6, it takes millions. This computational cost is what makes the chain secure.

---

## 3. Difficulty vs. Mining Effort

The following table was produced by running the mining loop on the same block at increasing difficulty levels on this machine:

| Difficulty | Leading Zeros Required | Attempts  | Time       |
|------------|------------------------|-----------|------------|
| 1          | `0`                    | 4         | < 1ms      |
| 2          | `00`                   | 70        | < 1ms      |
| 3          | `000`                  | 7,412     | 7.9ms      |
| 4          | `0000`                 | 82,916    | 145ms      |
| 5          | `00000`                | 247,688   | 294ms      |
| 6          | `000000`               | 3,724,089 | 3.3s       |

### Observation

Each additional leading zero requires roughly **16× more attempts** on average (since each hex character has 16 possible values). The results above confirm this — difficulty 3 to 4 is ~11× more attempts, difficulty 5 to 6 is ~15× more. This exponential growth is what makes high-difficulty chains expensive to tamper with.

This project uses **difficulty 3** as a balance between demonstrable proof-of-work and acceptable wait time during testing.

---

## 4. Design Decisions

### Integer amounts (`int64`)
Amounts are stored as `int64` instead of `float64`. Floating-point arithmetic is imprecise — `0.1 + 0.2 != 0.3` in IEEE 754. For a ledger, even a tiny rounding error is unacceptable. `int64` gives exact arithmetic up to ~9.2 × 10¹⁸.

### Deterministic genesis block
The genesis block uses a fixed timestamp constant (`1700000000`) instead of `time.Now()`. This ensures every fresh chain starts from the same root hash. A non-deterministic genesis means a saved `ledger.json` can never be reloaded correctly — the stored genesis hash won't match the newly generated one.

### JSON serialisation for hashing
The hash input uses `json.Marshal` on a fixed struct rather than `fmt.Sprintf`. String concatenation without separators causes collisions — index `12` + timestamp `3` is identical to index `1` + timestamp `23`. JSON keys and delimiters eliminate this ambiguity.

### FAUCET as coin source
Real blockchains create coins via a coinbase transaction in each mined block. This toy implementation uses a reserved sender name `FAUCET` that bypasses the balance check. It achieves the same goal — controlled coin creation — with minimal complexity.

### Pending pool
Transactions are added to a pending pool first and only committed to the chain when `Mine Block` is chosen. This matches the real blockchain flow and allows multiple transactions to be batched into one block.

---

## 5. Discussion Questions

**Q: How does the previous-hash link make tampering with an old block impractical in a real chain, even though it is trivial in your local toy?**

In this toy, there is only one node, so an attacker who controls the machine can re-mine every block from the tampered one onwards — there is no competition. In a real network (Bitcoin, Ethereum), thousands of honest nodes are continuously mining new blocks on top of the legitimate chain. To replace a block buried 6 blocks deep, an attacker would need to re-mine those 6 blocks *and* keep pace with the entire honest network simultaneously. At difficulty levels used in production (Bitcoin's difficulty is astronomically higher than difficulty 6), this requires more than 50% of the total network hash power — the so-called 51% attack. The previous-hash link means tampering one block forces re-mining all descendants, and the honest network's head start makes catching up computationally infeasible.

---

**Q: Proof-of-work is one way to decide who may add the next block. Name at least one alternative and give one advantage and one drawback versus proof-of-work.**

**Proof-of-Stake (PoS)** — used by Ethereum since the Merge (2022).

Instead of burning CPU cycles to find a nonce, validators lock up ("stake") cryptocurrency as collateral. The protocol pseudo-randomly selects a validator to propose the next block, weighted by stake size.

- **Advantage:** Energy consumption is orders of magnitude lower. PoW requires continuous computation; PoS requires only holding coins. Ethereum's switch to PoS reduced its energy use by ~99.95%.
- **Drawback:** Wealth concentration risk — validators with more stake have proportionally more influence, which can centralise control among large holders. PoW distributes influence by hardware and electricity access instead, which is a different but arguably more open form of competition.

---

**Q: List three concrete ways your toy differs from a production blockchain. Pick one and sketch how you would add it.**

**Three differences:**

1. **No transaction signatures.** Any sender name can be typed — there is no cryptographic proof that the person submitting the transaction actually owns the account. In Bitcoin/Ethereum, every transaction is signed with the sender's private key and verified against their public key.

2. **No Merkle tree.** This toy hashes the raw transaction slice directly. Production blockchains summarise all transactions in a block into a single Merkle root hash. This allows lightweight clients to verify a single transaction is in a block without downloading the entire block.

3. **Single node — no consensus.** There is no network of peers, no block propagation, and no fork resolution. A production blockchain must handle competing chains (forks) and agree on the canonical chain via a longest-chain or finality rule.

**Sketch: adding transaction signatures**

Go's `crypto/ecdsa` and `crypto/elliptic` packages provide everything needed:

1. On account creation, generate an ECDSA key pair (`ecdsa.GenerateKey`). The public key is the account address; the private key stays with the user.
2. When creating a transaction, sign a hash of `(sender, recipient, amount)` with the private key (`ecdsa.Sign`). Store the signature bytes in the `Transaction` struct.
3. In `AddTransaction` and during chain validation, verify the signature against the sender's known public key (`ecdsa.Verify`). Reject any transaction whose signature does not match.

This would prevent anyone from spending coins they do not own, even if they know the account name.

---

## 6. Known Limitations

- No transaction signatures — any sender name is accepted without cryptographic proof of ownership
- Single node only — no peer-to-peer networking or consensus
- No Merkle tree — transactions are hashed as a raw slice
- No coinbase reward for miners
- Transaction IDs are random and not verified during chain replay
