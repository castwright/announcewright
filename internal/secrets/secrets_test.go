package secrets

import (
	"errors"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestService(t *testing.T) {
	t.Setenv("ANNOUNCEWRIGHT_KEYRING_SERVICE", "")
	t.Setenv("ANNOUNCER_KEYRING_SERVICE", "")
	if s, _ := Service(); s != "announcewright" {
		t.Errorf("default = %q", s)
	}
	t.Setenv("ANNOUNCER_KEYRING_SERVICE", "announcer-test")
	if s, _ := Service(); s != "announcer-test" {
		t.Errorf("announcer's variable = %q", s)
	}
	t.Setenv("ANNOUNCEWRIGHT_KEYRING_SERVICE", "announcewright-test")
	if s, _ := Service(); s != "announcewright-test" {
		t.Errorf("override = %q", s)
	}
	for _, bad := range []string{"castwright", "castwright/x"} {
		t.Setenv("ANNOUNCEWRIGHT_KEYRING_SERVICE", bad)
		if _, err := Service(); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
}

// The keyring wrapper, against go-keyring's in-memory mock: never the real
// keyring in tests.
func TestKeyring(t *testing.T) {
	keyring.MockInit()
	t.Setenv("ANNOUNCEWRIGHT_KEYRING_SERVICE", "announcewright-test")
	k, err := NewKeyring()
	if err != nil {
		t.Fatal(err)
	}
	testStore(t, k)
}

func TestMemory(t *testing.T) {
	testStore(t, NewMemory())
}

func testStore(t *testing.T, s Store) {
	t.Helper()
	if _, err := s.Get("discord-tns"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty Get: %v", err)
	}
	if err := s.Set("discord-tns", "v1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("discord-tns", "v2"); err != nil {
		t.Fatal(err)
	}
	if v, err := s.Get("discord-tns"); err != nil || v != "v2" {
		t.Fatalf("Get = %q, %v", v, err)
	}
	if err := s.Delete("discord-tns"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("discord-tns"); err != nil {
		t.Fatalf("second Delete: %v", err)
	}
	if _, err := s.Get("discord-tns"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after Delete: %v", err)
	}
}

// Sign-ins announcer stored are found, copied across, and gone after a logout.
func TestKeyringAdoptsAnnouncer(t *testing.T) {
	keyring.MockInit()
	t.Setenv("ANNOUNCEWRIGHT_KEYRING_SERVICE", "")
	t.Setenv("ANNOUNCER_KEYRING_SERVICE", "")
	if err := keyring.Set("announcer", "discord", "old-hook"); err != nil {
		t.Fatal(err)
	}
	k, err := NewKeyring()
	if err != nil {
		t.Fatal(err)
	}
	if v, err := k.Get("discord"); err != nil || v != "old-hook" {
		t.Fatalf("Get = %q, %v", v, err)
	}
	if v, _ := keyring.Get("announcewright", "discord"); v != "old-hook" {
		t.Errorf("not copied across: %q", v)
	}
	if v, _ := keyring.Get("announcer", "discord"); v != "old-hook" {
		t.Errorf("the old entry should stay for an older announcer: %q", v)
	}
	// The new one wins once it's there.
	if err := k.Set("discord", "new-hook"); err != nil {
		t.Fatal(err)
	}
	if v, _ := k.Get("discord"); v != "new-hook" {
		t.Errorf("Get after Set = %q", v)
	}
	if err := k.Delete("discord"); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Get("discord"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a logout should remove both, got %v", err)
	}
	// An overridden service never reaches into announcer's.
	if err := keyring.Set("announcer", "bluesky", "x"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANNOUNCEWRIGHT_KEYRING_SERVICE", "announcewright-test")
	k, _ = NewKeyring()
	if _, err := k.Get("bluesky"); !errors.Is(err, ErrNotFound) {
		t.Errorf("override read announcer's entry: %v", err)
	}
}
