package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSectorAccessAndPermanentTokens(t *testing.T) {
	dsn := os.Getenv("SHIELD_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SHIELD_TEST_DATABASE_URL is required for PostgreSQL integration tests")
	}
	ctx := t.Context()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	setup, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer setup.Close()

	testSchema := "test_shield_" + hex.EncodeToString(randBytes()[:8])
	if _, err := setup.Exec(ctx, "CREATE SCHEMA "+testSchema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := setup.Exec(t.Context(), "DROP SCHEMA "+testSchema+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	config.ConnConfig.RuntimeParams["search_path"] = testSchema
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(ctx, schema); err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(randBytes())
	if err != nil {
		t.Fatal(err)
	}
	key, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		t.Fatal(err)
	}
	const admin = "integration-admin-token"
	handler := (service{db: db, cipher: key, admin: sha256.Sum256([]byte(admin))}).routes()

	request := func(method, path, token, body string, status int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		r.Header.Set("Authorization", "Bearer "+token)
		result := httptest.NewRecorder()
		handler.ServeHTTP(result, r)
		if result.Code != status {
			t.Fatalf("%s %s: got %d, want %d (%s)", method, path, result.Code, status, result.Body.String())
		}
		return result.Body.Bytes()
	}
	put := func(path, body string) {
		t.Helper()
		request(http.MethodPut, "/v1/admin/"+path, admin, body, 204)
	}
	issue := func(member, body string) (string, *string) {
		t.Helper()
		response := request(http.MethodPost, "/v1/admin/members/"+member+"/token", admin, body, 201)
		var result struct {
			Token   string  `json:"token"`
			Expires *string `json:"expires"`
		}
		if err := json.Unmarshal(response, &result); err != nil || result.Token == "" {
			t.Fatal("missing issued token", err)
		}
		return result.Token, result.Expires
	}
	count := func(token string, want int) {
		t.Helper()
		body := request(http.MethodGet, "/v1/secrets", token, "", 200)
		var items []secret
		if err := json.Unmarshal(body, &items); err != nil || len(items) != want {
			t.Fatalf("expected %d credentials, got %v (%v)", want, items, err)
		}
	}

	put("vaults/work", `{}`)
	for _, name := range []string{"shared", "personal", "draft"} {
		put("secrets/work/"+name, `{"kind":"login","fields":{"senha":"fixture"}}`)
	}
	for _, name := range []string{"shared", "personal"} {
		request(http.MethodPatch, "/v1/admin/secrets/work/"+name, admin, `{"published":true}`, 204)
	}
	put("sectors/engineering", `{"label":"Engenharia"}`)
	put("sectors/support", `{"label":"Suporte"}`)
	put("members/ana", `{"label":"Ana","sector":"engineering"}`)
	put("members/leo", `{"label":"Leo","sector":"support"}`)
	put("sector-grants/engineering/work/shared", "")
	put("sector-grants/engineering/work/draft", "")
	put("grants/ana/work/personal", "")
	put("grants/ana/work/shared", "")

	ana, expires := issue("ana", `{"permanent":true}`)
	if expires != nil {
		t.Fatal("permanent token has an expiry")
	}
	leo, expires := issue("leo", `{"hours":1}`)
	if expires == nil {
		t.Fatal("timed token lacks an expiry")
	}
	request(http.MethodPost, "/v1/admin/members/ana/token", admin, `{"hours":5,"permanent":true}`, 400)
	request(http.MethodGet, "/v1/me", ana, "", 200)
	count(ana, 2)
	count(leo, 0)

	const shared = "/v1/vaults/work/secrets/shared"
	const personal = "/v1/vaults/work/secrets/personal"
	request(http.MethodGet, shared+"?field=senha", ana, "", 200)
	request(http.MethodGet, personal, leo, "", 404)
	request(http.MethodGet, shared, leo, "", 404)
	request(http.MethodGet, "/v1/vaults/work/secrets/draft", ana, "", 404)
	request(http.MethodDelete, "/v1/admin/grants/ana/work/shared", admin, "", 204)
	request(http.MethodGet, shared, ana, "", 200)
	put("members/ana", `{"label":"Ana atualizada"}`)
	request(http.MethodGet, shared, ana, "", 200)
	put("members/ana", `{"label":"Ana","sector":""}`)
	request(http.MethodGet, shared, ana, "", 404)
	request(http.MethodGet, personal, ana, "", 200)
	put("members/ana", `{"label":"Ana","sector":"engineering"}`)
	request(http.MethodDelete, "/v1/admin/sector-grants/engineering/work/shared", admin, "", 204)
	request(http.MethodGet, shared, ana, "", 404)
	put("sector-grants/engineering/work/shared", "")
	request(http.MethodDelete, "/v1/admin/sectors/engineering", admin, "", 204)
	request(http.MethodGet, shared, ana, "", 404)
	request(http.MethodGet, personal, ana, "", 200)

	if _, err := db.Exec(ctx, "UPDATE tokens SET expires=$1 WHERE member='leo'", time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	request(http.MethodGet, "/v1/me", leo, "", 401)
	replacement, _ := issue("ana", `{"permanent":true}`)
	request(http.MethodGet, personal, ana, "", 401)
	request(http.MethodGet, personal, replacement, "", 200)
	request(http.MethodDelete, "/v1/admin/members/ana/token", admin, "", 204)
	request(http.MethodGet, personal, replacement, "", 401)
}
