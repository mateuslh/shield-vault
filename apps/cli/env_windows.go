package main

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func setUserEnv(name, value string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, "Environment", registry.SET_VALUE)
	if err != nil {
		return errors.New("falha ao abrir as variáveis de ambiente do usuário")
	}
	defer key.Close()
	// REG_SZ preserves literal percent references in a secret.
	if err := key.SetStringValue(name, value); err != nil {
		return errors.New("falha ao gravar a variável de ambiente")
	}

	return notifyUserEnvironment()
}

func notifyUserEnvironment() error {
	const (
		broadcast     = 0xffff
		settingChange = 0x001a
		abortIfHung   = 0x0002
	)
	notify := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
	area, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return errors.New("variável gravada; reabra a sessão para carregar a atualização")
	}
	result, _, _ := notify.Call(broadcast, settingChange, 0, uintptr(unsafe.Pointer(area)), abortIfHung, 1000, 0)
	if result == 0 {
		return errors.New("variável gravada, mas o Windows não confirmou a atualização. Reabra a sessão para carregar o valor")
	}
	return nil
}
