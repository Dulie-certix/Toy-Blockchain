package tests

import (
	"testing"
	"toy-blockchain/node"
)

func TestAddPeer(t *testing.T) {
	ps := node.NewPeerSet(":8080")
	if err := ps.Add("localhost:8081"); err != nil {
		t.Errorf("expected no error, got: %v", err)
	}
}

func TestAddDuplicatePeer(t *testing.T) {
	ps := node.NewPeerSet(":8080")
	ps.Add("localhost:8081")
	if err := ps.Add("localhost:8081"); err == nil {
		t.Error("expected error for duplicate peer, got nil")
	}
}

func TestAddSelfPeer(t *testing.T) {
	ps := node.NewPeerSet(":8080")
	if err := ps.Add(":8080"); err == nil {
		t.Error("expected error when adding self as peer, got nil")
	}
}

func TestRemovePeerUnit(t *testing.T) {
	ps := node.NewPeerSet(":8080")
	ps.Add("localhost:8081")
	ps.Remove("localhost:8081")
	if len(ps.List()) != 0 {
		t.Error("expected empty list after remove")
	}
}

func TestRemoveNonExistentPeer(t *testing.T) {
	ps := node.NewPeerSet(":8080")
	ps.Remove("localhost:9999") // must not panic
}

func TestListPeersSorted(t *testing.T) {
	ps := node.NewPeerSet(":8080")
	ps.Add("localhost:8083")
	ps.Add("localhost:8081")
	ps.Add("localhost:8082")

	list := ps.List()
	if len(list) != 3 {
		t.Fatalf("expected 3 peers, got %d", len(list))
	}
	for i := 1; i < len(list); i++ {
		if list[i] < list[i-1] {
			t.Errorf("list not sorted: %v", list)
		}
	}
}

func TestListPeersIsACopy(t *testing.T) {
	ps := node.NewPeerSet(":8080")
	ps.Add("localhost:8081")
	list := ps.List()
	list[0] = "tampered"
	if ps.List()[0] == "tampered" {
		t.Error("List() should return a copy, not a reference to internal state")
	}
}
