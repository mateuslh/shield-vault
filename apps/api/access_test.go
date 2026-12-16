package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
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
	put("sectors/design", `{"label":"Design"}`)
	put("sector-grants/design/work/personal", "")
	put("members/ana", `{"label":"Ana","sectors":["engineering","design"]}`)
	request(http.MethodGet, shared, ana, "", 200)
	request(http.MethodGet, personal, ana, "", 200)
	request(http.MethodDelete, "/v1/admin/grants/ana/work/personal", admin, "", 204)
	request(http.MethodGet, personal, ana, "", 200)
	request(http.MethodGet, "/v1/catalog?limit=1&q=shared", ana, "", 200)
	request(http.MethodGet, "/v1/admin/browse/members?limit=1&q=design", admin, "", 200)
	request(http.MethodGet, "/v1/admin/browse/permissions?scope=member&id=ana&limit=1", admin, "", 200)

	fields := map[string]string{}
	for index := 0; index < 350; index++ {
		fields[fmt.Sprintf("field_%03d", index)] = "fixture-value"
	}
	body, err := json.Marshal(map[string]any{"kind": "login", "fields": fields})
	if err != nil {
		t.Fatal(err)
	}
	put("secrets/work/bulk", string(body))
	request(http.MethodPatch, "/v1/admin/secrets/work/bulk", admin, `{"published":true}`, 204)
	put("sector-grants/design/work/bulk", "")
	const bulk = "/v1/vaults/work/secrets/bulk"
	data := request(http.MethodGet, bulk+"/fields?limit=20&offset=20", ana, "", 200)
	var page struct {
		Items []string `json:"items"`
		More  bool     `json:"more"`
	}
	if err = json.Unmarshal(data, &page); err != nil || len(page.Items) != 20 || page.Items[0] != "field_020" || !page.More {
		t.Fatalf("invalid field page: %s (%v)", data, err)
	}
	request(http.MethodGet, bulk+"/fields", leo, "", 404)
	put("secrets/work/bulk/fields/field_250", `{"value":"changed"}`)
	data = request(http.MethodGet, bulk+"?field=field_250", ana, "", 200)
	if string(bytes.TrimSpace(data)) != `{"value":"changed"}` {
		t.Fatal("field update was not visible")
	}

	put("vaults/batch", `{}`)
	for _, name := range []string{"a", "b", "c"} {
		put("secrets/batch/"+name, `{"kind":"login","value":"fixture"}`)
		put("grants/ana/batch/"+name, "")
	}
	const batch = "/v1/admin/vaults/batch/publish"
	request(http.MethodPost, batch, leo, `{"all":true}`, 403)
	request(http.MethodPost, batch, admin, `{"names":["a","missing"]}`, 409)
	request(http.MethodGet, "/v1/vaults/batch/secrets/a", ana, "", 404)
	data = request(http.MethodPost, batch, admin, `{"names":["a","c"]}`, 200)
	if string(bytes.TrimSpace(data)) != `{"published":2}` {
		t.Fatal("unexpected batch result", string(data))
	}
	request(http.MethodGet, "/v1/vaults/batch/secrets/a", ana, "", 200)
	request(http.MethodGet, "/v1/vaults/batch/secrets/b", ana, "", 404)
	data = request(http.MethodPost, batch, admin, `{"all":true}`, 200)
	if string(bytes.TrimSpace(data)) != `{"published":1}` {
		t.Fatal("unexpected vault publication", string(data))
	}
	request(http.MethodGet, "/v1/vaults/batch/secrets/b", ana, "", 200)
	request(http.MethodGet, "/v1/vaults/work/secrets/draft", ana, "", 404)

	put("vaults/whole", `{}`)
	put("secrets/whole/one", `{"kind":"login","fields":{"user":"fixture"}}`)
	request(http.MethodPatch, "/v1/admin/secrets/whole/one", admin, `{"published":true}`, 204)
	const whole = "/v1/vaults/whole/secrets/"
	request(http.MethodGet, whole+"one", ana, "", 404)
	request(http.MethodPut, "/v1/admin/member-vault-grants/ana/whole", leo, "", 403)
	put("member-vault-grants/ana/whole", "")
	request(http.MethodGet, whole+"one?field=user", ana, "", 200)
	request(http.MethodGet, whole+"one/fields", ana, "", 200)
	request(http.MethodGet, whole+"one", leo, "", 404)
	put("secrets/whole/future", `{"kind":"login","value":"fixture"}`)
	request(http.MethodGet, whole+"future", ana, "", 404)
	request(http.MethodPatch, "/v1/admin/secrets/whole/future", admin, `{"published":true}`, 204)
	request(http.MethodGet, whole+"future", ana, "", 200)
	put("grants/ana/whole/one", "")
	data = request(http.MethodGet, "/v1/catalog?vault=whole", ana, "", 200)
	var wholePage pageResult
	if err := json.Unmarshal(data, &wholePage); err != nil || len(wholePage.Items) != 2 {
		t.Fatalf("expected two deduplicated whole-vault entries: %s (%v)", data, err)
	}
	request(http.MethodGet, "/v1/admin/browse/permission-vaults?scope=member&id=ana&q=whole", admin, "", 200)
	request(http.MethodGet, "/v1/admin/browse/permissions?scope=member&id=ana&vault=whole", admin, "", 200)
	request(http.MethodDelete, "/v1/admin/member-vault-grants/ana/whole", admin, "", 204)
	request(http.MethodGet, whole+"one", ana, "", 200)
	request(http.MethodGet, whole+"future", ana, "", 404)
	put("sector-vault-grants/design/whole", "")
	request(http.MethodGet, whole+"future", ana, "", 200)
	request(http.MethodGet, whole+"future", leo, "", 404)
	request(http.MethodDelete, "/v1/admin/sector-vault-grants/design/whole", admin, "", 204)
	request(http.MethodGet, whole+"future", ana, "", 404)

	login := httptest.NewRequest(http.MethodPost, "/v1/session", nil)
	login.Header.Set("Authorization", "Bearer "+admin)
	login.Header.Set("X-Vault-Session", "1")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, login)
	cookies := recorder.Result().Cookies()
	if recorder.Code != 200 || len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("browser session did not issue a protected cookie")
	}
	browserRequest := func(method, path string, csrf bool, want int) {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		r.AddCookie(cookies[0])
		if csrf {
			r.Header.Set("X-Vault-Session", "1")
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, r)
		if response.Code != want {
			t.Fatalf("browser %s %s: got %d, want %d", method, path, response.Code, want)
		}
	}
	browserRequest(http.MethodGet, "/v1/me", false, 200)
	browserRequest(http.MethodDelete, "/v1/admin/sectors/design", false, 403)
	browserRequest(http.MethodDelete, "/v1/session", true, 204)
	browserRequest(http.MethodGet, "/v1/me", false, 401)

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
