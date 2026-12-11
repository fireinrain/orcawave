package keychain

import (
	"errors"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestSetGetDeleteRoundTrip(t *testing.T) {
	if testing.Short() {
		t.Skip("keychain requires OS credential store")
	}
	const account = "orcawave-test-account"
	keyring.MockInit()

	if err := Set(account, "secret-value"); err != nil {
		t.Fatalf("set: %v", err)
	}
	got, err := Get(account)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got != "secret-value" {
		t.Fatalf("unexpected secret %q", got)
	}
	if err := Delete(account); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := Get(account); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestSetRejectsEmptyAccount(t *testing.T) {
	if err := Set("", "x"); err == nil {
		t.Fatal("expected error for empty account")
	}
}

func TestGetMissingReturnsErrNotFound(t *testing.T) {
	keyring.MockInit()
	if _, err := Get("no-such-account"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestDeleteMissingIsNoop(t *testing.T) {
	keyring.MockInit()
	if err := Delete("no-such-account"); err != nil {
		t.Fatalf("delete missing should be nil, got %v", err)
	}
}
