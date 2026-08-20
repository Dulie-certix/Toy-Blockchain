package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"
	"toy-blockchain/blockchain"
	"toy-blockchain/node"
	"toy-blockchain/transaction"
)

// ── helpers ───────────────────────────────────────────────────────────────────

type e2eNode struct {
	addr    string
	bc      *blockchain.Blockchain
	srv     *node.Server
	httpSrv *http.Server
}

func (n *e2eNode) url() string { return "http://" + n.addr }

// startE2ENode starts a real TCP server on addr and waits until it accepts connections.
// It does NOT register a t.Cleanup — caller controls lifetime via stopE2ENode.
func startE2ENode(addr string) (*e2eNode, error) {
	bc := blockchain.NewBlockchain(3, 0)
	kp, err := node.GenerateKeyPair()
	if err != nil {
		return nil, err
	}
	peers := node.NewPeerSet(addr)
	srv := node.NewServer(bc, kp, peers, "", "", 0)

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	httpSrv := &http.Server{Handler: srv}
	go httpSrv.Serve(ln) //nolint:errcheck

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			c.Close()
			return &e2eNode{addr: addr, bc: bc, srv: srv, httpSrv: httpSrv}, nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return nil, fmt.Errorf("server on %s never became ready", addr)
}

func stopE2ENode(n *e2eNode) {
	n.httpSrv.Shutdown(context.Background()) //nolint:errcheck
}

func e2ePost(t *testing.T, url, body string) int {
	t.Helper()
	resp, err := http.Post(url, "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func e2eDelete(targetURL, body string) {
	req, _ := http.NewRequest(http.MethodDelete, targetURL, bytes.NewBufferString(body))
	resp, err := http.DefaultClient.Do(req)
	if err == nil {
		resp.Body.Close()
	}
}

func getStatusE2E(t *testing.T, addr string) map[string]any {
	t.Helper()
	resp, err := http.Get("http://" + addr + "/status")
	if err != nil {
		t.Fatalf("GET /status %s: %v", addr, err)
	}
	defer resp.Body.Close()
	var m map[string]any
	json.NewDecoder(resp.Body).Decode(&m)
	return m
}

func blockCountE2E(t *testing.T, addr string) int {
	t.Helper()
	m := getStatusE2E(t, addr)
	v, ok := m["blocks"].(float64)
	if !ok {
		t.Fatalf("no 'blocks' field in status from %s", addr)
	}
	return int(v)
}

func pendingCountE2E(t *testing.T, addr string) int {
	t.Helper()
	m := getStatusE2E(t, addr)
	v, _ := m["pending"].(float64)
	return int(v)
}

func tipHashE2E(t *testing.T, addr string) string {
	t.Helper()
	resp, err := http.Get("http://" + addr + "/blockchain")
	if err != nil {
		t.Fatalf("GET /blockchain %s: %v", addr, err)
	}
	defer resp.Body.Close()
	var blocks []map[string]any
	json.NewDecoder(resp.Body).Decode(&blocks)
	if len(blocks) == 0 {
		return ""
	}
	h, _ := blocks[len(blocks)-1]["Hash"].(string)
	return h
}

func postTxE2E(t *testing.T, addr string, tx transaction.Transaction) int {
	t.Helper()
	body, _ := json.Marshal(tx)
	resp, err := http.Post("http://"+addr+"/transactions", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST /transactions %s: %v", addr, err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func mineE2E(t *testing.T, addr string) int {
	t.Helper()
	resp, err := http.Post("http://"+addr+"/mine", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /mine %s: %v", addr, err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func syncE2E(t *testing.T, target, source string) int {
	t.Helper()
	body := fmt.Sprintf(`{"address":%q}`, source)
	return e2ePost(t, "http://"+target+"/sync", body)
}

func wireFullMeshE2E(t *testing.T, nodes []*e2eNode) {
	t.Helper()
	for _, a := range nodes {
		for _, b := range nodes {
			if a.addr == b.addr {
				continue
			}
			body := fmt.Sprintf(`{"address":%q}`, b.addr)
			// Ignore errors — duplicate peer registrations return 400 which is fine.
			resp, err := http.Post(a.url()+"/peers", "application/json", bytes.NewBufferString(body))
			if err == nil {
				resp.Body.Close()
			}
		}
	}
}

func pollUntilE2E(t *testing.T, desc string, timeout time.Duration, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if f() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Errorf("timeout waiting for: %s", desc)
}

// pushTipE2E fetches the tip block from `from` and POSTs it to `to /blocks`.
func pushTipE2E(from, to string) {
	resp, err := http.Get("http://" + from + "/blockchain")
	if err != nil {
		return
	}
	defer resp.Body.Close()
	var blocks []json.RawMessage
	json.NewDecoder(resp.Body).Decode(&blocks)
	if len(blocks) == 0 {
		return
	}
	tip := blocks[len(blocks)-1]
	r, err := http.Post("http://"+to+"/blocks", "application/json", bytes.NewReader(tip))
	if err == nil {
		r.Body.Close()
	}
}

// ── integration test ──────────────────────────────────────────────────────────

func TestE2EThreeNodes(t *testing.T) {
	// Start all three nodes. We manage their lifetimes manually so we can
	// stop and restart Node3 in Scenario 3.
	n1, err := startE2ENode("127.0.0.1:8001")
	if err != nil {
		t.Fatalf("start node1: %v", err)
	}
	defer stopE2ENode(n1)

	n2, err := startE2ENode("127.0.0.1:8002")
	if err != nil {
		t.Fatalf("start node2: %v", err)
	}
	defer stopE2ENode(n2)

	n3, err := startE2ENode("127.0.0.1:8003")
	if err != nil {
		t.Fatalf("start node3: %v", err)
	}
	// n3 may be replaced in Scenario 3; defer uses the final value via pointer.
	defer func() { stopE2ENode(n3) }()

	wireFullMeshE2E(t, []*e2eNode{n1, n2, n3})

	// ── Scenario 1: Transaction propagation ──────────────────────────────────
	t.Run("Scenario1_TxPropagation", func(t *testing.T) {
		tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
		if code := postTxE2E(t, n1.addr, tx); code != http.StatusCreated {
			t.Fatalf("Node1 POST /transactions: expected 201, got %d", code)
		}

		pollUntilE2E(t, "Node2 receives tx", 3*time.Second, func() bool {
			return pendingCountE2E(t, n2.addr) >= 1
		})
		pollUntilE2E(t, "Node3 receives tx", 3*time.Second, func() bool {
			return pendingCountE2E(t, n3.addr) >= 1
		})

		if p := pendingCountE2E(t, n2.addr); p != 1 {
			t.Errorf("Node2: expected 1 pending tx, got %d", p)
		}
		if p := pendingCountE2E(t, n3.addr); p != 1 {
			t.Errorf("Node3: expected 1 pending tx, got %d", p)
		}
	})

	// ── Scenario 2: Block gossip ──────────────────────────────────────────────
	t.Run("Scenario2_BlockGossip", func(t *testing.T) {
		// Ensure Node2 has something to mine.
		if pendingCountE2E(t, n2.addr) == 0 {
			tx := transaction.NewTransaction(blockchain.Faucet, "Alice", 100)
			postTxE2E(t, n2.addr, tx)
		}

		if code := mineE2E(t, n2.addr); code != http.StatusCreated {
			t.Fatalf("Node2 POST /mine: expected 201, got %d", code)
		}

		wantBlocks := 2 // genesis + 1 mined
		pollUntilE2E(t, "Node1 receives mined block", 3*time.Second, func() bool {
			return blockCountE2E(t, n1.addr) >= wantBlocks
		})
		pollUntilE2E(t, "Node3 receives mined block", 3*time.Second, func() bool {
			return blockCountE2E(t, n3.addr) >= wantBlocks
		})

		for _, nd := range []*e2eNode{n1, n2, n3} {
			if c := blockCountE2E(t, nd.addr); c != wantBlocks {
				t.Errorf("Node %s: expected %d blocks, got %d", nd.addr, wantBlocks, c)
			}
		}
		h1, h2, h3 := tipHashE2E(t, n1.addr), tipHashE2E(t, n2.addr), tipHashE2E(t, n3.addr)
		if h1 != h2 || h2 != h3 {
			t.Errorf("tip mismatch after block gossip: %s / %s / %s", h1, h2, h3)
		}
	})

	// ── Scenario 3: Node3 stop → mine → restart → sync ───────────────────────
	t.Run("Scenario3_SyncAfterRestart", func(t *testing.T) {
		stopE2ENode(n3)

		// Mine 2 more blocks on Node1 while Node3 is offline.
		for i := 0; i < 2; i++ {
			tx := transaction.NewTransaction(blockchain.Faucet, "Bob", 50)
			postTxE2E(t, n1.addr, tx)
			time.Sleep(time.Second) // timestamp invariant
			if code := mineE2E(t, n1.addr); code != http.StatusCreated {
				t.Fatalf("Node1 mine %d: expected 201, got %d", i+1, code)
			}
		}

		// Node2 should receive the gossiped blocks.
		pollUntilE2E(t, "Node2 catches up to 4 blocks", 5*time.Second, func() bool {
			return blockCountE2E(t, n2.addr) >= 4
		})

		// Restart Node3 — reassign the outer n3 so the defer above uses the new one.
		var restartErr error
		n3, restartErr = startE2ENode("127.0.0.1:8003")
		if restartErr != nil {
			t.Fatalf("restart node3: %v", restartErr)
		}
		wireFullMeshE2E(t, []*e2eNode{n1, n2, n3})

		if code := syncE2E(t, n3.addr, n1.addr); code != http.StatusOK {
			t.Fatalf("Node3 POST /sync: expected 200, got %d", code)
		}

		wantBlocks := blockCountE2E(t, n1.addr)
		if c := blockCountE2E(t, n3.addr); c != wantBlocks {
			t.Errorf("Node3 after sync: expected %d blocks, got %d", wantBlocks, c)
		}
		if tipHashE2E(t, n3.addr) != tipHashE2E(t, n1.addr) {
			t.Errorf("Node3 tip does not match Node1 after sync")
		}
	})

	// ── Scenario 4: Fork + convergence ───────────────────────────────────────
	//
	// Isolate Node1 and Node2 so each mines an independent block at the same
	// height, creating a fork. Then reconnect, push tips, and use POST /sync
	// as a fallback to guarantee convergence.
	t.Run("Scenario4_ForkAndConvergence", func(t *testing.T) {
		// Fully isolate n1 and n2 from all peers so no gossip interferes.
		for _, peer := range []string{n2.addr, n3.addr} {
			e2eDelete(n1.url()+"/peers", fmt.Sprintf(`{"address":%q}`, peer))
		}
		for _, peer := range []string{n1.addr, n3.addr} {
			e2eDelete(n2.url()+"/peers", fmt.Sprintf(`{"address":%q}`, peer))
		}

		baseBlocks := blockCountE2E(t, n1.addr)

		// Seed distinct txs so the two blocks will have different hashes.
		postTxE2E(t, n1.addr, transaction.NewTransaction(blockchain.Faucet, "ForkA", 10))
		postTxE2E(t, n2.addr, transaction.NewTransaction(blockchain.Faucet, "ForkB", 20))

		time.Sleep(time.Second) // ensure timestamp > previous tip

		// Mine independently — both must succeed because they are isolated.
		done := make(chan int, 2)
		go func() { done <- mineE2E(t, n1.addr) }()
		go func() { done <- mineE2E(t, n2.addr) }()
		c1, c2 := <-done, <-done
		if c1 != http.StatusCreated || c2 != http.StatusCreated {
			t.Fatalf("isolated mine: got %d and %d (both must be 201)", c1, c2)
		}

		if blockCountE2E(t, n1.addr) <= baseBlocks {
			t.Errorf("Node1: chain did not grow beyond base %d", baseBlocks)
		}
		if blockCountE2E(t, n2.addr) <= baseBlocks {
			t.Errorf("Node2: chain did not grow beyond base %d", baseBlocks)
		}

		// Reconnect n1 ↔ n2 and push each tip to the other to trigger fork
		// detection / reorg via the gossip path.
		e2ePost(t, n1.url()+"/peers", fmt.Sprintf(`{"address":%q}`, n2.addr))
		e2ePost(t, n2.url()+"/peers", fmt.Sprintf(`{"address":%q}`, n1.addr))
		pushTipE2E(n1.addr, n2.addr)
		pushTipE2E(n2.addr, n1.addr)
		time.Sleep(300 * time.Millisecond)

		// Both nodes produced blocks at the same height (equal-length fork).
		// A single-block reorg cannot resolve equal-length forks, so we break
		// the tie by mining one more block on Node1, making its chain longer.
		// Node2 will then accept it via POST /sync.
		if tipHashE2E(t, n1.addr) != tipHashE2E(t, n2.addr) {
			postTxE2E(t, n1.addr, transaction.NewTransaction(blockchain.Faucet, "Tiebreak", 1))
			time.Sleep(time.Second)
			if code := mineE2E(t, n1.addr); code != http.StatusCreated {
				t.Fatalf("tiebreak mine on Node1: expected 201, got %d", code)
			}
			syncE2E(t, n2.addr, n1.addr)
		}

		pollUntilE2E(t, "Node1 and Node2 converge", 5*time.Second, func() bool {
			return tipHashE2E(t, n1.addr) == tipHashE2E(t, n2.addr)
		})

		// Sync Node3 from the winner.
		wireFullMeshE2E(t, []*e2eNode{n1, n2, n3})
		syncE2E(t, n3.addr, n1.addr)

		pollUntilE2E(t, "Node3 converges with Node1", 5*time.Second, func() bool {
			return tipHashE2E(t, n3.addr) == tipHashE2E(t, n1.addr)
		})
	})

	// ── Final state: all nodes agree ──────────────────────────────────────────
	t.Run("FinalState_AllNodesAgree", func(t *testing.T) {
		h1 := tipHashE2E(t, n1.addr)
		h2 := tipHashE2E(t, n2.addr)
		h3 := tipHashE2E(t, n3.addr)

		if h1 == "" {
			t.Fatal("Node1 returned empty tip hash")
		}
		if h1 != h2 {
			t.Errorf("Node1 tip %s != Node2 tip %s", h1, h2)
		}
		if h1 != h3 {
			t.Errorf("Node1 tip %s != Node3 tip %s", h1, h3)
		}

		c1 := blockCountE2E(t, n1.addr)
		c2 := blockCountE2E(t, n2.addr)
		c3 := blockCountE2E(t, n3.addr)
		if c1 != c2 || c1 != c3 {
			t.Errorf("block count mismatch: Node1=%d Node2=%d Node3=%d", c1, c2, c3)
		}

		for _, nd := range []*e2eNode{n1, n2, n3} {
			m := getStatusE2E(t, nd.addr)
			if valid, _ := m["valid"].(bool); !valid {
				t.Errorf("Node %s reports invalid chain", nd.addr)
			}
		}

		t.Logf("Final state: %d blocks, tip=%s", c1, h1)
		t.Logf("Node1 valid=%v  Node2 valid=%v  Node3 valid=%v",
			getStatusE2E(t, n1.addr)["valid"],
			getStatusE2E(t, n2.addr)["valid"],
			getStatusE2E(t, n3.addr)["valid"],
		)
	})
}
