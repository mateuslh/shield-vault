// Command shield retrieves credentials authorized for the current collaborator.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strings"
	"time"
)

const usage = `Mateus Hemkemeier Vaults CLI

Uso
  shield install      (instala no perfil do Windows)
  shield configure    (configura o token no perfil do Windows)
  shield get [--raw] [--field CAMPO] <cofre> <credencial>
  shield exec [--field CAMPO] <VAR> <cofre> <credencial> -- <programa> [args...]
  shield env set [--field CAMPO] <VAR> <cofre> <credencial>  (perfil do usuário no Windows)
  shield list
  shield whoami
  shield help

Ambiente
  SHIELD_URL         URL do serviço (HTTPS, ou HTTP em loopback)
  SHIELD_USER_TOKEN  Token individual, injetado no ambiente do processo

O comando get retorna JSON. Use --raw para emitir somente o valor,
sem acrescentar uma quebra de linha. Erros são escritos em stderr.
`

var identifier = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], runtimeEnv, os.Stdout); err != nil {
		var child *exec.ExitError
		if errors.As(err, &child) && child.ExitCode() > 0 {
			os.Exit(child.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "shield:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, getenv func(string) string, out io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		_, err := io.WriteString(out, usage)
		return err
	}
	if args[0] == "exec" || args[0] == "env" {
		return inject(ctx, args, getenv, out)
	}
	var path string
	var raw bool
	switch args[0] {
	case "install", "configure":
		if len(args) != 1 {
			return errors.New("uso: shield " + args[0])
		}
		if args[0] == "install" {
			return installCLI(getenv, out)
		}
		return configureCLI(ctx, getenv, out)
	case "get":
		flags := flag.NewFlagSet("get", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		flags.BoolVar(&raw, "raw", false, "somente o valor")
		field := flags.String("field", "", "campo da credencial")
		if err := flags.Parse(args[1:]); errors.Is(err, flag.ErrHelp) {
			_, err := io.WriteString(out, usage)
			return err
		} else if err != nil {
			return errors.New("opção inválida. Consulte shield help")
		}
		if flags.NArg() != 2 || !identifier.MatchString(flags.Arg(0)) || !identifier.MatchString(flags.Arg(1)) {
			return errors.New("uso: shield get [--raw] [--field CAMPO] <cofre> <credencial>")
		}
		var err error
		path, err = selectedSecretPath(flags.Arg(0), flags.Arg(1), *field)
		if err != nil {
			return err
		}
	case "list", "whoami":
		if len(args) != 1 {
			return errors.New("consulte shield help para ver os comandos")
		}
		path = "/v1/secrets"
		if args[0] == "whoami" {
			path = "/v1/me"
		}
	default:
		return errors.New("comando desconhecido. Consulte shield help")
	}
	body, err := fetch(ctx, getenv, path)
	if err != nil {
		return err
	}
	if raw {
		value, err := secretValue(body)
		if err != nil {
			return err
		}
		_, err = io.WriteString(out, value)
		return err
	}
	_, err = out.Write(append([]byte(strings.TrimSpace(string(body))), '\n'))
	return err
}

func selectedSecretPath(vault, name, field string) (string, error) {
	path := "/v1/vaults/" + vault + "/secrets/" + name
	if field != "" {
		if !identifier.MatchString(field) {
			return "", errors.New("nome de campo inválido")
		}
		path += "?field=" + field
	}
	return path, nil
}

func secretValue(body []byte) (string, error) {
	var secret struct {
		Value *string `json:"value"`
	}
	if json.Unmarshal(body, &secret) != nil || secret.Value == nil {
		return "", errors.New("resposta sem valor único. Para uma credencial com campos, use --field")
	}
	return *secret.Value, nil
}

func fetch(ctx context.Context, getenv func(string) string, path string) ([]byte, error) {
	base, err := endpoint(strings.TrimSpace(getenv("SHIELD_URL")))
	if err != nil {
		return nil, err
	}
	token := strings.TrimSpace(getenv("SHIELD_USER_TOKEN"))
	if token == "" {
		return nil, errors.New("configure SHIELD_USER_TOKEN no ambiente")
	}

	route, query, _ := strings.Cut(path, "?")
	base.Path = strings.TrimRight(base.Path, "/") + route
	base.RawQuery = query
	base.RawPath = ""
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil {
		return nil, errors.New("URL do serviço inválida")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	client := &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, errors.New("falha ao conectar ao serviço")
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errors.New("token inválido, expirado ou sem acesso")
	case http.StatusNotFound:
		return nil, errors.New("credencial indisponível")
	default:
		return nil, fmt.Errorf("resposta inesperada do serviço (HTTP %d)", response.StatusCode)
	}
	const limit = 8 << 20
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || len(body) > limit || !json.Valid(body) {
		return nil, errors.New("resposta inválida ou muito grande")
	}
	return body, nil
}

func endpoint(value string) (*url.URL, error) {
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("configure SHIELD_URL com a URL do serviço")
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme != "https" && !(u.Scheme == "http" && (strings.EqualFold(u.Hostname(), "localhost") || ip.IsLoopback())) {
		return nil, errors.New("SHIELD_URL exige HTTPS fora de loopback")
	}
	return u, nil
}
