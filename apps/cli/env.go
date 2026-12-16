package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
)

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func inject(ctx context.Context, args []string, getenv func(string) string, out io.Writer) error {
	persistent := args[0] == "env"
	var name, vault, credential string
	if persistent {
		if len(args) != 5 || args[1] != "set" {
			return errors.New("uso: shield env set <VAR> <cofre> <credencial>")
		}
		if runtime.GOOS != "windows" {
			return errors.New("env set está disponível no Windows. Use shield exec para injetar no processo")
		}
		name, vault, credential = args[2], args[3], args[4]
	} else {
		if len(args) < 6 || args[4] != "--" || args[5] == "" {
			return errors.New("uso: shield exec <VAR> <cofre> <credencial> -- <programa> [args...]")
		}
		name, vault, credential = args[1], args[2], args[3]
	}
	if !envName.MatchString(name) || !identifier.MatchString(vault) || !identifier.MatchString(credential) {
		return errors.New("nome de variável, cofre ou credencial inválido")
	}
	body, err := fetch(ctx, getenv, secretPath(vault, credential))
	if err != nil {
		return err
	}
	value, err := secretValue(body)
	if err != nil {
		return err
	}
	if strings.ContainsRune(value, 0) {
		return errors.New("o valor contém NUL e não pode ser definido no ambiente")
	}
	if persistent {
		return setUserEnv(name, value)
	}
	cmd := exec.CommandContext(ctx, args[5], args[6:]...)
	// os/exec keeps the last value for a key, case-insensitively on Windows.
	cmd.Env = append(cmd.Environ(), name+"="+value)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, out, os.Stderr
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil {
		if errors.As(err, &exit) {
			return exit
		}
		return errors.New("falha ao executar o programa")
	}
	return nil
}
