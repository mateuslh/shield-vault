package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetRaw(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/vaults/cofre/secrets/chave" || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("requisição sem a rota ou autorização esperada")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, `{"value":"linha 1\nlinha 2"}`)
	}))
	defer server.Close()

	var out bytes.Buffer
	if err := run(context.Background(), []string{"get", "--raw", "cofre", "chave"}, testEnv(server.URL), &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "linha 1\nlinha 2" {
		t.Fatalf("saída inesperada: %q", out.String())
	}
}

func TestRedirectIsRejected(t *testing.T) {
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("a CLI seguiu o redirecionamento")
	}))
	defer destination.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()

	var out bytes.Buffer
	if err := run(context.Background(), []string{"list"}, testEnv(server.URL), &out); err == nil || out.Len() != 0 {
		t.Fatal("o redirecionamento deve retornar erro com stdout vazio")
	}
}

func testEnv(address string) func(string) string {
	return func(key string) string {
		return map[string]string{"SHIELD_URL": address, "SHIELD_USER_TOKEN": "fixture"}[key]
	}
}
