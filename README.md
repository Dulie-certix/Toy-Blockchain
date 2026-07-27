# Toy Blockchain

A command-line blockchain ledger simulator written in Go.

## Requirements

- Go 1.22 or later

## Build & Run

```bash
# Clone the repo
git clone <repo-url>
cd toy-blockchain

# Build
go build -o toy-blockchain .

# Run
./toy-blockchain
```

Or run directly without building:

```bash
go run main.go
```

## Run Tests

```bash
go test ./tests/... -v
```

## Project Structure

```
toy-blockchain/
├── block/          # Block struct and hash calculation
├── blockchain/     # Chain management, balance tracking, transaction validation
├── cli/            # Command-line interface (menu, input, flow)
├── ledger/         # Print chain and balances
├── mining/         # Proof-of-work mining
├── storage/        # Save/load chain to ledger.json
├── tests/          # Test suite
├── transaction/    # Transaction struct
├── utils/          # SHA-256 hash utility
├── validation/     # Chain validation (5 invariants)
└── main.go
```

## Usage

The CLI follows this flow:

```
1. Add Transaction   → adds to pending pool
2. Mine Block        → mines all pending transactions into a new block
3. Print Ledger      → shows all blocks and transactions
4. Show Balances     → shows current balance for all users
5. Validate Chain    → checks all 5 invariants, reports first invalid block
6. Save Blockchain   → saves chain to ledger.json
7. Exit
```

### Example Session

```
# Fund Alice via FAUCET
Sender: FAUCET
Recipient: Alice
Amount: 100

# Mine the block
> Choose 2 (Mine Block)

# Alice sends to Bob
Sender: Alice
Recipient: Bob
Amount: 40

# Mine again
> Choose 2 (Mine Block)

# Check balances
> Choose 4 (Show Balances)
  Alice  : 60
  Bob    : 40
```

### Rules

- `FAUCET` is the reserved sender for creating coins — it has no balance limit
- All other senders must have sufficient balance
- Negative or zero amounts are rejected
- The chain is saved automatically after each successful mine

## Design Decisions

- **`int64` amounts** — avoids floating-point rounding errors that would corrupt a ledger
- **Deterministic genesis** — fixed timestamp constant so every fresh chain starts from the same root hash, making `ledger.json` reloadable
- **JSON serialisation for hashing** — `json.Marshal` adds field separators, preventing hash collisions from string concatenation
- **FAUCET sender** — reserved name that bypasses the balance check, acting as a coinbase mechanism to introduce initial funds
- **Pending pool** — transactions queue in `Blockchain.Pending` and are only committed when `Mine Block` is chosen, matching real blockchain flow
- **Atomic save** — writes to `ledger.json.tmp` first, then renames, so a crash mid-write never corrupts the saved chain

## Known Limitations

- Save is not atomic — a crash mid-write could corrupt `ledger.json`
- No peer-to-peer networking
- Single-node only
