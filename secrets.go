package main

import (
	"errors"

	"github.com/zalando/go-keyring"
)

// The Blizzard client secret is kept in the OS credential store (Windows
// Credential Manager, the Secret Service on Linux), never in the settings
// file: Blizzard's API terms (section 2.12) require it to stay confidential.
//
// The Client ID can be kept there too, when the user ticks "Remember Client ID
// on this PC": the credential store outlives the settings file, which an MSIX
// uninstall deletes.
const (
	keyringService      = "UGRHelperApp"
	keyringUser         = "blizzard-client-secret"
	keyringClientIDUser = "blizzard-client-id"
)

// secretStore is one entry in the credential store, behind an interface so
// tests can use keyring.MockInit's in-memory store.
type secretStore interface {
	Get() (string, error)
	Set(secret string) error
	Delete() error
}

// keyringItem is the credential store entry with this user name.
type keyringItem string

func (k keyringItem) Get() (string, error) {
	s, err := keyring.Get(keyringService, string(k))
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return s, err
}

func (k keyringItem) Set(value string) error {
	return keyring.Set(keyringService, string(k), value)
}

func (k keyringItem) Delete() error {
	err := keyring.Delete(keyringService, string(k))
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// osKeyring is the client secret's entry.
type osKeyring struct{}

func (osKeyring) Get() (string, error)    { return keyringItem(keyringUser).Get() }
func (osKeyring) Set(secret string) error { return keyringItem(keyringUser).Set(secret) }
func (osKeyring) Delete() error           { return keyringItem(keyringUser).Delete() }
