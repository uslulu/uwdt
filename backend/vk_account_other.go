//go:build !darwin && !windows

package backend

import "errors"

func vkAccountSupported() bool { return false }

func openVKAccountLogin() (string, error) {
	return "", errors.New("вход в VK доступен в UWDT для macOS и Windows")
}
