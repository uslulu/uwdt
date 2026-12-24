package backend

import (
	"context"
	"errors"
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
	values, valid := strings.CutPrefix(session, "remixsid=")
	sid, token, paired := strings.Cut(values, "; p=")
	if !valid || !paired || sid == "" || token == "" || strings.ContainsAny(sid+token, "; \t\r\n") {
		return errors.New("вход в VK не завершён")
	}
	if err := keyring.Set(vkAccountService, vkAccountUser, session); err != nil {
		return errors.New("не удалось сохранить сессию VK в системном хранилище")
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
