package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
	"golang.org/x/term"
)

const productionURL = "https://shield-api.mateuslh.com"

func installCLI(getenv func(string) string, out io.Writer) error {
	local, err := os.UserCacheDir()
	if err != nil {
		return errors.New("não foi possível localizar o perfil do Windows")
	}
	directory := filepath.Join(local, "Programs", "HemkemeierVaults", "bin")
	if strings.ContainsAny(directory, ";\"") {
		return errors.New("o caminho do perfil contém caracteres incompatíveis com o PATH")
	}
	destination := filepath.Join(directory, "shield.exe")
	source, err := os.Executable()
	if err != nil {
		return errors.New("não foi possível localizar o executável")
	}

	key, _, err := registry.CreateKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return errors.New("não foi possível abrir o ambiente do usuário")
	}
	defer key.Close()

	previous, kind, err := key.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		kind = registry.SZ
	} else if err != nil {
		return errors.New("não foi possível ler o PATH do usuário")
	}

	targetURL, _, err := key.GetStringValue("SHIELD_URL")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return errors.New("não foi possível ler SHIELD_URL no perfil")
	}
	needsURL := strings.TrimSpace(targetURL) == ""
	if needsURL {
		targetURL = strings.TrimSpace(getenv("SHIELD_URL"))
		if targetURL == "" {
			targetURL = productionURL
		}
		if _, err := endpoint(targetURL); err != nil {
			return err
		}
	}

	if err := installExecutable(source, destination); err != nil {
		return err
	}
	updated := appendUserPath(previous, directory, kind == registry.EXPAND_SZ)
	if updated != previous {
		if kind == registry.EXPAND_SZ {
			err = key.SetExpandStringValue("Path", updated)
		} else {
			err = key.SetStringValue("Path", updated)
		}
		if err != nil {
			return errors.New("o executável foi copiado, mas não foi possível atualizar o PATH do usuário")
		}
	}
	if needsURL {
		if err := key.SetStringValue("SHIELD_URL", targetURL); err != nil {
			return errors.New("a CLI foi instalada, mas não foi possível salvar SHIELD_URL")
		}
	}
	_, err = fmt.Fprintf(out, "Shield instalado em %s\nAbra um novo PowerShell pelo menu Iniciar e rode shield configure.\n", destination)
	if err != nil {
		return err
	}
	if err := notifyUserEnvironment(); err != nil {
		_, err = fmt.Fprintln(out, "Se o novo terminal ainda usar o PATH antigo, saia do Windows e entre novamente.")
	}
	return err
}

func appendUserPath(previous, directory string, expand bool) string {
	for _, part := range filepath.SplitList(previous) {
		part = strings.Trim(strings.TrimSpace(part), "\"")
		if expand {
			if expanded, err := registry.ExpandString(part); err == nil {
				part = expanded
			}
		}
		if strings.EqualFold(filepath.Clean(part), filepath.Clean(directory)) {
			return previous
		}
	}
	if previous == "" || strings.HasSuffix(previous, ";") {
		return previous + directory
	}
	return previous + ";" + directory
}

func installExecutable(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return errors.New("não foi possível abrir o executável para instalação")
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return errors.New("não foi possível identificar o executável")
	}
	if installed, err := os.Stat(destination); err == nil && os.SameFile(info, installed) {
		return nil
	}
	folder := filepath.Dir(destination)
	if err := os.MkdirAll(folder, 0755); err != nil {
		return errors.New("não foi possível criar a pasta de instalação")
	}
	temporary, err := os.CreateTemp(folder, "shield-*.tmp")
	if err != nil {
		return errors.New("não foi possível preparar o executável na pasta do usuário")
	}
	defer os.Remove(temporary.Name())
	_, copyErr := io.Copy(temporary, input)
	closeErr := temporary.Close()
	if copyErr != nil || closeErr != nil {
		return errors.New("não foi possível copiar o executável")
	}
	if err := os.Rename(temporary.Name(), destination); err != nil {
		return errors.New("não foi possível substituir shield.exe. Feche os processos da CLI e tente novamente")
	}
	return nil
}

func configureCLI(ctx context.Context, getenv func(string) string, out io.Writer) error {
	address := strings.TrimSpace(getenv("SHIELD_URL"))
	if address == "" {
		address = productionURL
	}
	if _, err := endpoint(address); err != nil {
		return err
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("abra um PowerShell interativo para configurar o token")
	}
	fmt.Fprint(os.Stderr, "Cole seu token individual do Vault: ")
	secret, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return errors.New("não foi possível ler o token")
	}
	defer clear(secret)
	token := strings.TrimSpace(string(secret))
	if token == "" || len(token) > 512 {
		return errors.New("informe um token individual válido")
	}
	body, err := fetch(ctx, func(key string) string {
		if key == "SHIELD_USER_TOKEN" {
			return token
		}
		return address
	}, "/v1/me")
	if err != nil {
		return err
	}
	var profile struct {
		Role string `json:"role"`
	}
	if json.Unmarshal(body, &profile) != nil || profile.Role != "member" {
		return errors.New("use um token individual de colaborador")
	}
	if err := setUserEnv("SHIELD_USER_TOKEN", token); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Token salvo no perfil em SHIELD_USER_TOKEN. Use shield whoami para conferir.")
	return err
}

func runtimeEnv(key string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	if key != "SHIELD_URL" && key != "SHIELD_USER_TOKEN" {
		return ""
	}
	environment, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer environment.Close()
	value, kind, err := environment.GetStringValue(key)
	if err != nil {
		return ""
	}
	if kind == registry.EXPAND_SZ {
		if expanded, err := registry.ExpandString(value); err == nil {
			return expanded
		}
	}
	return value
}
