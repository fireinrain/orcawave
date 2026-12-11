package keychain

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

const serviceName = "orcawave"

var ErrNotFound = errors.New("keychain: secret not found")

func Set(account, secret string) error {
	if account == "" {
		return errors.New("keychain: empty account")
	}
	if err := keyring.Set(serviceName, account, secret); err != nil {
		return fmt.Errorf("store secret for %q: %w", account, err)
	}
	return nil
}

func Get(account string) (string, error) {
	secret, err := keyring.Get(serviceName, account)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", fmt.Errorf("load secret for %q: %w", account, ErrNotFound)
		}
		return "", fmt.Errorf("load secret for %q: %w", account, err)
	}
	return secret, nil
}

func Delete(account string) error {
	err := keyring.Delete(serviceName, account)
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("delete secret for %q: %w", account, err)
	}
	return nil
}
