package cli

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

var stdinReader = bufio.NewReader(os.Stdin)

func ReadChoice() int {
	var choice int
	if _, err := fmt.Scan(&choice); err != nil {
		readNewline()
		return -1
	}
	readNewline() // consume the trailing newline after the number
	return choice
}

// readLine reads a full line from stdin, trimming whitespace.
func readLine() string {
	line, _ := stdinReader.ReadString('\n')
	return strings.TrimSpace(line)
}

// readNewline discards the rest of the current input line.
func readNewline() {
	stdinReader.ReadString('\n') //nolint:errcheck
}

// normalizeAddr ensures addr is always "host:port" format.
// Examples:
//   "8001"           → "localhost:8001"
//   ":8001"          → "localhost:8001"
//   "192.168.1.5"    → "192.168.1.5:8001"  (no port → error, user must give port)
//   "192.168.1.5:8001" → "192.168.1.5:8001"
//   "localhost:8001" → "localhost:8001"
func normalizeAddr(addr string) string {
	if addr == "" {
		return addr
	}
	// Port only: "8001"
	if _, err := strconv.Atoi(addr); err == nil {
		return "localhost:" + addr
	}
	// ":8001" form
	if strings.HasPrefix(addr, ":") {
		return "localhost" + addr
	}
	// Already has host:port — check with net.SplitHostPort
	if _, _, err := net.SplitHostPort(addr); err == nil {
		return addr
	}
	// Bare IP or hostname without port — cannot connect, return as-is
	// so the caller gets a meaningful error from the HTTP client.
	return addr
}
