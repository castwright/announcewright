// Package secrets keeps webhook URLs, app passwords and tokens in the OS
// keyring: Keychain on macOS, Secret Service on Linux, Credential Manager on
// Windows. Nothing secret is ever written to config, history or a log.
//
// Everything lives under one keyring service, "announcewright", one entry per
// target id. ANNOUNCEWRIGHT_KEYRING_SERVICE moves it to another service, which is
// how tests and the bench keep off real sign-ins. It is never "castwright":
// the engine's sign-ins live there.
//
// Announcewright was announcer until 0.7. Sign-ins stored under the old
// "announcer" service are still found: the first read copies each one across,
// and a logout removes both.
package secrets

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/zalando/go-keyring"
)

// DefaultService is the keyring service secrets live under.
const DefaultService = "announcewright"

// LegacyService is where announcer kept them before the rename.
const LegacyService = "announcer"

// ErrNotFound is Get's answer when nothing is stored.
var ErrNotFound = errors.New("not in the keyring")

// Store reads and writes one secret per account (a target id, or "app:<name>"
// for a developer app's secret).
type Store interface {
	Get(account string) (string, error)
	Set(account, value string) error
	Delete(account string) error
}

// Service is the keyring service to use: $ANNOUNCEWRIGHT_KEYRING_SERVICE, or
// "announcewright".
func Service() (string, error) {
	s := strings.TrimSpace(os.Getenv("ANNOUNCEWRIGHT_KEYRING_SERVICE"))
	if s == "" {
		// announcer's name for it, so an old test setup stays off real sign-ins.
		s = strings.TrimSpace(os.Getenv("ANNOUNCER_KEYRING_SERVICE"))
	}
	if s == "" {
		return DefaultService, nil
	}
	if s == "castwright" || strings.HasPrefix(s, "castwright/") {
		return "", fmt.Errorf("ANNOUNCEWRIGHT_KEYRING_SERVICE=%s is the engine's keyring service; pick another", s)
	}
	return s, nil
}

// Keyring is the OS keyring.
type Keyring struct {
	service string
	legacy  string // announcer's service, read when service has nothing; "" for none
}

// NewKeyring returns the OS keyring under Service().
func NewKeyring() (*Keyring, error) {
	s, err := Service()
	if err != nil {
		return nil, err
	}
	k := &Keyring{service: s}
	if s == DefaultService {
		k.legacy = LegacyService
	}
	return k, nil
}

// ServiceName is the keyring service this store uses.
func (k *Keyring) ServiceName() string { return k.service }

// Get returns the stored secret, or ErrNotFound. One only announcer had is
// copied across first.
func (k *Keyring) Get(account string) (string, error) {
	v, err := keyring.Get(k.service, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return k.adopt(account)
	}
	if err != nil {
		// The keyring's own error never holds the secret, but say which
		// entry so a locked keyring is easy to spot.
		return "", fmt.Errorf("keyring %s/%s: %w", k.service, account, err)
	}
	return v, nil
}

// adopt copies account's secret from the legacy service, when there is one.
// The old entry stays, so an older announcer still works; a logout removes it.
func (k *Keyring) adopt(account string) (string, error) {
	if k.legacy == "" {
		return "", ErrNotFound
	}
	v, err := keyring.Get(k.legacy, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("keyring %s/%s: %w", k.legacy, account, err)
	}
	if err := k.Set(account, v); err != nil {
		return "", err
	}
	return v, nil
}

// Set stores a secret, replacing any before it.
func (k *Keyring) Set(account, value string) error {
	if err := keyring.Set(k.service, account, value); err != nil {
		return fmt.Errorf("keyring %s/%s: %w", k.service, account, err)
	}
	return nil
}

// Delete removes a secret, and announcer's copy of it, so the next read
// can't bring it back. Removing one that isn't there is fine.
func (k *Keyring) Delete(account string) error {
	for _, service := range []string{k.service, k.legacy} {
		if service == "" {
			continue
		}
		err := keyring.Delete(service, account)
		if err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return fmt.Errorf("keyring %s/%s: %w", service, account, err)
		}
	}
	return nil
}

// Memory is a Store for tests.
type Memory struct {
	mu sync.Mutex
	m  map[string]string
}

// NewMemory returns an empty in-memory store.
func NewMemory() *Memory { return &Memory{m: map[string]string{}} }

// Get returns the stored secret, or ErrNotFound.
func (s *Memory) Get(account string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[account]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

// Set stores a secret.
func (s *Memory) Set(account, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[account] = value
	return nil
}

// Delete removes a secret.
func (s *Memory) Delete(account string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, account)
	return nil
}
