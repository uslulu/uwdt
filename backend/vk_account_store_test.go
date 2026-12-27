package backend

import (
	"errors"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestVKStorageFailure(t *testing.T) {
	const session = "remixsid=synthetic; p=test"
	keyring.MockInitWithError(errors.New("synthetic private data"))
	defer keyring.MockInit()
	for _, err := range []error{saveVKAccountSession(session), (&App{}).LogoutVKAccount()} {
		if err == nil || strings.Contains(err.Error(), "synthetic") {
			t.Fatal("failure missing or exposed")
		}
	}
	keyring.MockInit()
	if err := saveVKAccountSession(session); err != nil {
		t.Fatal(err)
	}
	if err := saveVKAccountSession("remixsid=invalid"); err == nil {
		t.Fatal("accepted broken session")
	}
	if got, err := keyring.Get(vkAccountService, vkAccountUser); err != nil || got != session {
		t.Fatal("old session lost")
	}
	if err := (&App{}).LogoutVKAccount(); err != nil {
		t.Fatal(err)
	}
}
