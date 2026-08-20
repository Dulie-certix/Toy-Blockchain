package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"toy-blockchain/blockchain"
	"toy-blockchain/cli"
	"toy-blockchain/mining"
	"toy-blockchain/node"
	"toy-blockchain/storage"
	"toy-blockchain/wallet"
)

func main() {
	dataFile     := flag.String("data-file", "ledger.json", "path to the chain data file")
	httpPort     := flag.String("http-port", "", "HTTP API port, e.g. 8080 (disabled if empty)")
	identityFile := flag.String("identity-file", "", "path to node identity key file")
	walletsFile  := flag.String("wallets-file", "", "path to wallets file")
	syncSecs     := flag.Int("sync-interval", 10, "auto-sync interval in seconds (0 = disabled)")
	initialPeers := flag.String("peers", "", "comma-separated list of peer addresses to connect on startup")
	noCLI        := flag.Bool("no-cli", false, "disable interactive CLI (for Docker / headless mode)")
	flag.Parse()

	if *dataFile == "ledger.json" && *httpPort != "" {
		*dataFile = "ledger-" + *httpPort + ".json"
	}

	fmt.Println()
	fmt.Println("══════════════════════════════════")
	fmt.Println("       Toy Blockchain Node        ")
	fmt.Println("══════════════════════════════════")

	bc := storage.InitializeBlockchain(*dataFile)

	if bc == nil {
		// Only ask interactive questions when NOT in headless/Docker mode
		// and when no peers were provided via flags.
		if *initialPeers == "" && !*noCLI {
			reader := bufio.NewReader(os.Stdin)
			fmt.Println()
			fmt.Println("No existing blockchain found.")
			fmt.Print("Peer address to sync from (leave blank for new chain): ")
			peerAddr, _ := reader.ReadString('\n')
			peerAddr = strings.TrimSpace(peerAddr)
			if peerAddr != "" {
				if _, err := strconv.Atoi(peerAddr); err == nil {
					peerAddr = "localhost:" + peerAddr
				} else if strings.HasPrefix(peerAddr, ":") {
					peerAddr = "localhost" + peerAddr
				}
				*initialPeers = peerAddr
				if *httpPort == "" {
					fmt.Print("HTTP port for this node (e.g. 8002): ")
					portLine, _ := reader.ReadString('\n')
					portLine = strings.TrimSpace(portLine)
					if portLine != "" {
						*httpPort = portLine
						*dataFile = "ledger-" + *httpPort + ".json"
					}
				}
			}
		}
		if *initialPeers == "" {
			bc = blockchain.NewBlockchain(mining.Difficulty, mining.MaxTransactions)
			fmt.Printf("New blockchain created  difficulty=%d  max-txs=%d\n", mining.Difficulty, mining.MaxTransactions)
		} else {
			bc = blockchain.NewBlockchain(mining.Difficulty, mining.MaxTransactions)
			fmt.Println("No local chain found — will sync from peers.")
		}
	} else {
		genesis, _ := bc.GetBlock(0)
		mining.ActiveDifficulty = genesis.Difficulty
		fmt.Printf("Blockchain loaded  blocks=%d  difficulty=%d  max-txs=%d\n",
			bc.Size(), genesis.Difficulty, genesis.MaxTransactions)
	}

	wf := *walletsFile
	if wf == "" {
		if *httpPort != "" {
			wf = "wallets-" + *httpPort + ".json"
		} else {
			wf = "wallets.json"
		}
	}
	ws, err := wallet.NewWalletStore(wf)
	if err != nil {
		fmt.Println("Failed to load wallets:", err)
		return
	}
	fmt.Printf("Wallets file: %s\n", wf)

	// Derive mempool file path.
	mempoolFile := ""
	if *httpPort != "" {
		mempoolFile = "mempool-" + *httpPort + ".json"
	}

	// Restore mempool from disk if available.
	if mempoolFile != "" {
		storage.LoadMempool(bc, mempoolFile)
	}

	var srv *node.Server
	if *httpPort != "" {
		keyFile := *identityFile
		if keyFile == "" {
			keyFile = "identity-" + *httpPort + ".json"
		}
		kp, err := node.InitializeKeyPair(keyFile)
		if err != nil {
			fmt.Println("Failed to initialize key pair:", err)
			return
		}
		addr := ":" + *httpPort
		peers := node.NewPeerSet(addr)
		if *initialPeers != "" {
			for _, p := range strings.Split(*initialPeers, ",") {
				p = strings.TrimSpace(p)
				if p != "" {
					peers.Add(p) //nolint:errcheck
				}
			}
		}
		srv = node.NewServer(bc, kp, peers, *dataFile, mempoolFile, time.Duration(*syncSecs)*time.Second)
		fmt.Printf("HTTP API listening on %s\n", addr)
		go func() {
			if err := srv.Start(addr); err != nil {
				fmt.Println("HTTP server error:", err)
			}
		}()
		if *initialPeers != "" {
			time.Sleep(200 * time.Millisecond)
			srv.StartupSync()
			if g, ok := bc.GetBlock(0); ok {
				mining.ActiveDifficulty = g.Difficulty
			}
			if bc.Size() > 1 {
				g, _ := bc.GetBlock(0)
				fmt.Printf("Synced from peers  blocks=%d  difficulty=%d  max-txs=%d\n",
					bc.Size(), g.Difficulty, g.MaxTransactions)
			} else {
				fmt.Println("Peers unreachable — starting with empty chain.")
			}
		}
	}

	cli.Start(bc, *dataFile, ws, srv, *noCLI)
}
