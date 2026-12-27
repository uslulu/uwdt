package backend

import (
	"errors"
	"os"
	"os/exec"
	"testing"

	"github.com/google/uuid"
	"github.com/zalando/go-keyring"
)

// Run in a fresh test process because other vault tests replace the global
// keyring provider. Never use an existing account or the VK service.
func TestNativeKeychainRoundTrip(t *testing.T) {
	if os.Getenv("UWDT_TEST_NATIVE_KEYCHAIN") != "1" {
		t.Skip("opt-in macOS Keychain test")
	}
	if os.Getenv("UWDT_KEYCHAIN_CHILD") != "1" {
		c := exec.Command(os.Args[0], "-test.run=^TestNativeKeychainRoundTrip$", "-test.timeout=30s")
		c.Env = append(os.Environ(), "UWDT_KEYCHAIN_CHILD=1")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("Keychain test: %v %s", err, out)
		}
		return
	}
	service := "UWDT temporary test " + uuid.NewString()
	id := uuid.NewString()
	if _, err := keyring.Get(service, id); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("initial lookup: %v", err)
	}
	defer func() {
		if err := keyring.Delete(service, id); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			t.Errorf("cleanup %s: %v", service, err)
		}
		if _, err := keyring.Get(service, id); !errors.Is(err, keyring.ErrNotFound) {
			t.Errorf("cleanup not confirmed: %s", service)
		}
	}()
	for _, value := range []string{"synthetic-key", "synthetic-replacement"} {
		if err := keyring.Set(service, id, value); err != nil {
			t.Fatal(err)
		}
		got, err := keyring.Get(service, id)
		if err != nil || got != value {
			t.Fatalf("round trip failed: %v", err)
		}
	}
}
