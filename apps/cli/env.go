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
	rest := args[1:]
	if persistent {
		if len(rest) == 0 || rest[0] != "set" {
			return errors.New("uso: shield env set [--field CAMPO] <VAR> <cofre> <credencial>")
		}
		rest = rest[1:]
	}
	var field string
	if len(rest) >= 2 && rest[0] == "--field" {
		field, rest = rest[1], rest[2:]
		if field == "" {
			return errors.New("nome de campo inválido")
		}
	}
	if persistent {
		if len(rest) != 3 {
			return errors.New("uso: shield env set [--field CAMPO] <VAR> <cofre> <credencial>")
		}
		if runtime.GOOS != "windows" {
			return errors.New("env set está disponível no Windows. Use shield exec para injetar no processo")
		}
	} else if len(rest) < 5 || rest[3] != "--" || rest[4] == "" {
		return errors.New("uso: shield exec [--field CAMPO] <VAR> <cofre> <credencial> -- <programa> [args...]")
	}
	name, vault, credential := rest[0], rest[1], rest[2]
	if !envName.MatchString(name) || !identifier.MatchString(vault) || !identifier.MatchString(credential) {
		return errors.New("nome de variável, cofre ou credencial inválido")
	}
	path, err := selectedSecretPath(vault, credential, field)
	if err != nil {
		return err
	}
	body, err := fetch(ctx, getenv, path)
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
	cmd := exec.CommandContext(ctx, rest[4], rest[5:]...)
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
