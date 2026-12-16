package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"shield-vault/apps/web"
)

//go:embed schema.sql
var schema string

type service struct {
	db     *pgxpool.Pool
	cipher cipher.AEAD
	admin  [32]byte
}

var slug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func main() {
	key, err := base64.RawURLEncoding.DecodeString(os.Getenv("VAULT_KEY"))
	admin, dsn := os.Getenv("ADMIN_TOKEN"), os.Getenv("DATABASE_URL")
	if err != nil || len(key) != 32 || len(admin) < 32 || len(admin) > 512 || dsn == "" {
		log.Fatal("configure DATABASE_URL, VAULT_KEY (32 bytes em base64url) e ADMIN_TOKEN (32 a 512 caracteres)")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		log.Fatal(err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatal("DATABASE_URL inválida")
	}
	config.MaxConns = 12
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		log.Fatal("falha ao configurar PostgreSQL")
	}
	defer db.Close()
	if _, err := db.Exec(ctx, schema); err != nil {
		log.Fatal("falha ao inicializar o PostgreSQL")
	}
	cancel()
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	s := service{db, aead, sha256.Sum256([]byte(admin))}
	server := &http.Server{Addr: addr, Handler: s.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 16 << 10}
	log.Printf("Shield Vault em %s", addr)
	log.Fatal(server.ListenAndServe())
}

func (s service) routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(web.Files))
	mux.HandleFunc("GET /v1/me", s.me)
	mux.HandleFunc("POST /v1/session", s.startSession)
	mux.HandleFunc("DELETE /v1/session", s.endSession)
	mux.HandleFunc("GET /v1/secrets", s.list)
	mux.HandleFunc("GET /v1/catalog", s.catalog)
	mux.HandleFunc("GET /v1/vaults/{vault}/secrets/{name}/fields", s.memberFields)
	mux.HandleFunc("GET /v1/vaults/{vault}/secrets/{name}", s.read)
	s.registerAdmin(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}
func (s service) auth(r *http.Request) ([]byte, bool) {
	digest := s.requestDigest(r)
	return digest, s.isAdmin(digest)
}
func (s service) isAdmin(digest []byte) bool {
	return subtle.ConstantTimeCompare(digest, s.admin[:]) == 1
}
func (s service) collaborator(w http.ResponseWriter, r *http.Request) []byte {
	digest, admin := s.auth(r)
	if digest == nil || admin {
		fail(w, 401, "Informe um token de colaborador.")
		return nil
	}
	return digest
}
func (s service) me(w http.ResponseWriter, r *http.Request) {
	profile, err := s.profile(r, s.requestDigest(r))
	if tokenError(w, err) {
		return
	}
	reply(w, 200, profile)
}

const memberSectorIDs = `SELECT m.sector WHERE m.sector IS NOT NULL
 UNION ALL SELECT ms.sector FROM member_sectors ms WHERE ms.member=m.id`

const activeToken = ` WHERE t.digest=$1 AND (t.expires IS NULL OR t.expires>now())`

// These predicates use the member alias m and take the resource's vault expression.
func directVaultAccess(vault string) string {
	return `EXISTS (SELECT 1 FROM vault_member_grants vg WHERE vg.member=m.id AND vg.vault=` + vault + `)`
}

func inheritedVaultAccess(vault string) string {
	return `EXISTS (SELECT 1 FROM vault_sector_grants vg WHERE vg.sector IN (` + memberSectorIDs + `) AND vg.vault=` + vault + `)`
}

var credentialScope = ` FROM tokens t JOIN members m ON m.id=t.member
 LEFT JOIN secrets x ON x.vault=$2 AND x.name=$3 AND x.published AND (
   EXISTS (SELECT 1 FROM grants g WHERE g.member=m.id AND g.vault=x.vault AND g.name=x.name)
   OR EXISTS (SELECT 1 FROM sector_grants sg WHERE sg.sector IN (` + memberSectorIDs + `) AND sg.vault=x.vault AND sg.name=x.name)
   OR ` + directVaultAccess("x.vault") + `
   OR ` + inheritedVaultAccess("x.vault") + `
 )`

func (s service) read(w http.ResponseWriter, r *http.Request) {
	digest := s.collaborator(w, r)
	if digest == nil {
		return
	}
	vault, name := r.PathValue("vault"), r.PathValue("name")
	if !slug.MatchString(vault) || !slug.MatchString(name) {
		fail(w, 404, "Credencial indisponível.")
		return
	}
	field := r.URL.Query().Get("field")
	if field != "" && !slug.MatchString(field) {
		fail(w, 400, "Nome de campo inválido.")
		return
	}
	var payload []byte
	var structured bool
	err := s.db.QueryRow(r.Context(), `SELECT x.payload, x.field_names IS NOT NULL`+credentialScope+activeToken, digest, vault, name).Scan(&payload, &structured)
	if tokenError(w, err) {
		return
	}
	if payload == nil {
		fail(w, 404, "Credencial indisponível.")
		return
	}
	value, err := s.cipher.Open(nil, nil, payload, []byte(vault+"/"+name))
	if err != nil {
		storageError(w, err)
		return
	}
	if structured {
		var fields map[string]string
		if err := json.Unmarshal(value, &fields); err != nil {
			storageError(w, err)
			return
		}
		if field == "" {
			response := map[string]any{"fields": fields}
			if legacy, ok := fields["value"]; ok {
				response["value"] = legacy
			}
			reply(w, 200, response)
			return
		}
		selected, ok := fields[field]
		if !ok {
			fail(w, 404, "Campo indisponível.")
			return
		}
		reply(w, 200, map[string]string{"value": selected})
		return
	}
	if field != "" && field != "value" {
		fail(w, 404, "Campo indisponível.")
		return
	}
	reply(w, 200, map[string]string{"value": string(value)})
}

type secret struct {
	Vault      string   `json:"vault"`
	Name       string   `json:"name"`
	Kind       string   `json:"kind"`
	Published  bool     `json:"published"`
	FieldNames []string `json:"field_names,omitempty"`
}

func (s service) list(w http.ResponseWriter, r *http.Request) {
	digest := s.collaborator(w, r)
	if digest == nil {
		return
	}
	rows, err := s.db.Query(r.Context(), `SELECT a.vault,a.name,a.kind,a.field_names FROM tokens t
 JOIN members m ON m.id=t.member
 LEFT JOIN LATERAL (`+visibleCredentials+`) a ON true`+activeToken+` ORDER BY a.vault,a.name`, digest)
	if err != nil {
		storageError(w, err)
		return
	}
	defer rows.Close()
	result := []secret{}
	valid := false
	for rows.Next() {
		valid = true
		var vault, name, kind *string
		var names []string
		if err := rows.Scan(&vault, &name, &kind, &names); err != nil {
			storageError(w, err)
			return
		}
		if vault != nil {
			result = append(result, secret{Vault: *vault, Name: *name, Kind: *kind, Published: true, FieldNames: names})
		}
	}
	if err := rows.Err(); err != nil {
		storageError(w, err)
		return
	}
	if !valid {
		tokenError(w, pgx.ErrNoRows)
		return
	}
	reply(w, 200, result)
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
func fail(w http.ResponseWriter, status int, message string) {
	reply(w, status, map[string]string{"error": message})
}
func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(target) != nil || dec.Decode(new(any)) != io.EOF {
		fail(w, 400, "Corpo JSON inválido ou muito grande.")
		return false
	}
	return true
}
func tokenError(w http.ResponseWriter, err error) bool {
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 401, "Token inválido ou expirado.")
		return true
	}
	if err != nil {
		storageError(w, err)
		return true
	}
	return false
}
