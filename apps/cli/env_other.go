//go:build !windows

package main

import "errors"

func setUserEnv(_, _ string) error {
	return errors.New("env set está disponível no Windows")
}
