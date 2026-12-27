package backend

import (
	"context"
	"errors"
	"runtime"
	"strings"

	"github.com/zalando/go-keyring"
	core "wg-turn-client"
)

const vkAccountService = "UWDT VK account"
const vkAccountUser = "calls"

func loadVKAccountSession() (string, error) {
	if !vkAccountSupported() {
		return "", nil
	}
	session, err := keyring.Get(vkAccountService, vkAccountUser)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", errors.New("не удалось прочитать сессию VK из системного хранилища")
	}
	return session, nil
}

func (a *App) VKAccountStatus() (string, error) {
	if !vkAccountSupported() {
		return "unsupported", nil
	}
	session, err := loadVKAccountSession()
	if err != nil {
		return "", err
	}
	if session != "" {
		return "linked", nil
	}
	return "unlinked", nil
}

func (a *App) LoginVKAccount() error {
	session, err := openVKAccountLogin()
	if err != nil {
		return err
	}
	return saveVKAccountSession(session)
}

func saveVKAccountSession(session string) error {
	values, valid := strings.CutPrefix(session, "remixsid=")
	sid, token, paired := strings.Cut(values, "; p=")
	// go-keyring on macOS starts security before checking its 4096-byte
	// command limit. Reserve room for base64 expansion and command arguments.
	if (runtime.GOOS == "darwin" && len(session) > 2900) || !valid || !paired || sid == "" || token == "" || strings.ContainsAny(sid+token, "; \t\r\n") {
		return errors.New("вход в VK не завершён")
	}
	if err := keyring.Set(vkAccountService, vkAccountUser, session); err != nil {
		return errors.New("не удалось сохранить сессию VK в системном хранилище")
	}
	stored, err := keyring.Get(vkAccountService, vkAccountUser)
	if err != nil || stored != session {
		return errors.New("не удалось подтвердить сохранение сессии VK")
	}
	return nil
}

func (a *App) LogoutVKAccount() error {
	if err := keyring.Delete(vkAccountService, vkAccountUser); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return errors.New("не удалось удалить сессию VK из системного хранилища")
	}
	return nil
}

func (a *App) CreateWorkspaceCall() (string, error) {
	return core.CreateWorkspaceCall(context.Background())
}
