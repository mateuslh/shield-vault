//go:build !windows

package main

import (
	"context"
	"errors"
	"io"
	"os"
)

func setUserEnv(_, _ string) error {
	return errors.New("env set está disponível no Windows")
}

func installCLI(_ func(string) string, _ io.Writer) error {
	return errors.New("install está disponível no Windows")
}

func configureCLI(_ context.Context, _ func(string) string, _ io.Writer) error {
	return errors.New("configure está disponível no Windows. Defina SHIELD_URL e SHIELD_USER_TOKEN no ambiente")
}

func runtimeEnv(key string) string { return os.Getenv(key) }
