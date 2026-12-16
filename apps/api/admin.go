package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (s service) registerAdmin(mux *http.ServeMux) {
	handle := func(pattern string, handler http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if _, admin := s.auth(r); !admin {
				fail(w, 403, "Acesso administrativo necessário.")
				return
			}
			for _, key := range []string{"vault", "name", "member"} {
				if value := r.PathValue(key); value != "" && !slug.MatchString(value) {
					fail(w, 400, "Identificador inválido.")
					return
				}
			}
			handler(w, r)
		})
	}
	handle("GET /v1/admin/state", s.state)
	handle("PUT /v1/admin/vaults/{vault}", s.vault)
	handle("PUT /v1/admin/secrets/{vault}/{name}", s.secret)
	handle("PATCH /v1/admin/secrets/{vault}/{name}", s.publish)
	handle("PUT /v1/admin/members/{member}", s.member)
	handle("POST /v1/admin/members/{member}/token", s.issue)
	handle("PUT /v1/admin/grants/{member}/{vault}/{name}", func(w http.ResponseWriter, r *http.Request) {
		s.change(w, r, false, `INSERT INTO grants(member,vault,name) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, r.PathValue("member"), r.PathValue("vault"), r.PathValue("name"))
	})
	handle("DELETE /v1/admin/grants/{member}/{vault}/{name}", func(w http.ResponseWriter, r *http.Request) {
		s.change(w, r, false, `DELETE FROM grants WHERE member=$1 AND vault=$2 AND name=$3`, r.PathValue("member"), r.PathValue("vault"), r.PathValue("name"))
	})
	handle("DELETE /v1/admin/members/{member}/token", func(w http.ResponseWriter, r *http.Request) {
		s.change(w, r, false, `DELETE FROM tokens WHERE member=$1`, r.PathValue("member"))
	})
	handle("DELETE /v1/admin/members/{member}", func(w http.ResponseWriter, r *http.Request) {
		s.change(w, r, true, `DELETE FROM members WHERE id=$1`, r.PathValue("member"))
	})
	handle("DELETE /v1/admin/vaults/{vault}", func(w http.ResponseWriter, r *http.Request) {
		s.change(w, r, true, `DELETE FROM vaults WHERE id=$1`, r.PathValue("vault"))
	})
	handle("DELETE /v1/admin/secrets/{vault}/{name}", func(w http.ResponseWriter, r *http.Request) {
		s.change(w, r, true, `DELETE FROM secrets WHERE vault=$1 AND name=$2`, r.PathValue("vault"), r.PathValue("name"))
	})
}

func (s service) state(w http.ResponseWriter, r *http.Request) {
	var body []byte
	err := s.db.QueryRow(r.Context(), `SELECT json_build_object(
 'vaults', (SELECT coalesce(json_agg(v ORDER BY id),'[]') FROM vaults v),
 'secrets', (SELECT coalesce(json_agg(x ORDER BY vault,name),'[]') FROM (SELECT vault,name,kind,published FROM secrets) x),
 'members', (SELECT coalesce(json_agg(m ORDER BY id),'[]') FROM (
   SELECT members.*, t.expires FROM members LEFT JOIN tokens t ON t.member=members.id) m),
 'grants', (SELECT coalesce(json_agg(g ORDER BY member,vault,name),'[]') FROM grants g)
 )`).Scan(&body)
	if err != nil {
		storageError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(body)
}

func (s service) vault(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Description string `json:"description"`
	}
	if !decode(w, r, &input) {
		return
	}
	if len(input.Description) > 512 {
		fail(w, 400, "Descrição muito longa.")
		return
	}
	s.saveRecord(w, r, `INSERT INTO vaults VALUES($1,$2)`,
		`ON CONFLICT(id) DO UPDATE SET description=EXCLUDED.description`, r.PathValue("vault"), input.Description)
}
func (s service) secret(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Kind  string `json:"kind"`
		Value string `json:"value"`
	}
	if !decode(w, r, &input) {
		return
	}
	if !slug.MatchString(input.Kind) || input.Value == "" || len(input.Value) > 8192 {
		fail(w, 400, "Informe um tipo válido e um valor de até 8192 bytes.")
		return
	}
	vault, name := r.PathValue("vault"), r.PathValue("name")
	encrypted := s.cipher.Seal(nil, nil, []byte(input.Value), []byte(vault+"/"+name))
	s.saveRecord(w, r, `INSERT INTO secrets(vault,name,kind,payload,published) VALUES($1,$2,$3,$4,false)`,
		`ON CONFLICT(vault,name) DO UPDATE SET kind=EXCLUDED.kind,payload=EXCLUDED.payload`, vault, name, input.Kind, encrypted)
}
func (s service) publish(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Published *bool `json:"published"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Published == nil {
		fail(w, 400, "Informe o estado de publicação.")
		return
	}
	s.change(w, r, true, `UPDATE secrets SET published=$3 WHERE vault=$1 AND name=$2`, r.PathValue("vault"), r.PathValue("name"), *input.Published)
}
func (s service) member(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Label string `json:"label"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.Label = strings.TrimSpace(input.Label)
	if input.Label == "" || len(input.Label) > 160 {
		fail(w, 400, "Informe um nome de até 160 bytes.")
		return
	}
	s.saveRecord(w, r, `INSERT INTO members VALUES($1,$2)`,
		`ON CONFLICT(id) DO UPDATE SET label=EXCLUDED.label`, r.PathValue("member"), input.Label)
}
func (s service) issue(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Hours int `json:"hours"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Hours < 1 || input.Hours > 2160 {
		fail(w, 400, "A validade deve ser de 1 a 2160 horas.")
		return
	}
	token := "sv_" + base64.RawURLEncoding.EncodeToString(randBytes())
	digest := sha256.Sum256([]byte(token))
	var expires string
	err := s.db.QueryRow(r.Context(), `INSERT INTO tokens(digest,member,expires)
 VALUES($1,$2,now()+make_interval(hours => $3))
 ON CONFLICT(member) DO UPDATE SET digest=EXCLUDED.digest,expires=EXCLUDED.expires
 RETURNING expires::text`, digest[:], r.PathValue("member"), input.Hours).Scan(&expires)
	if err != nil {
		storageError(w, err)
		return
	}
	reply(w, 201, map[string]string{"token": token, "expires": expires})
}

func randBytes() []byte {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return b
}

// Conditional creation must never replace a record used by existing grants.
func (s service) saveRecord(w http.ResponseWriter, r *http.Request, insert, onConflict string, args ...any) {
	if r.Header.Get("If-None-Match") != "*" {
		s.change(w, r, false, insert+" "+onConflict, args...)
		return
	}
	result, err := s.db.Exec(r.Context(), insert+" ON CONFLICT DO NOTHING", args...)
	if err != nil {
		storageError(w, err)
		return
	}
	if result.RowsAffected() == 0 {
		fail(w, http.StatusPreconditionFailed, "Este identificador já está em uso.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s service) change(w http.ResponseWriter, r *http.Request, mustExist bool, sql string, args ...any) {
	result, err := s.db.Exec(r.Context(), sql, args...)
	if err != nil {
		storageError(w, err)
		return
	}
	if mustExist && result.RowsAffected() == 0 {
		fail(w, 404, "Registro indisponível.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func storageError(w http.ResponseWriter, err error) {
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &pgErr) && pgErr.Code == "23503":
		fail(w, 409, "Registro relacionado inexistente ou ainda em uso.")
	case errors.As(err, &pgErr) && pgErr.Code == "22021":
		fail(w, 400, "Texto contém caracteres inválidos.")
	case errors.Is(err, pgx.ErrNoRows):
		fail(w, 404, "Registro indisponível.")
	default:
		fail(w, 500, "Falha ao acessar o armazenamento.")
	}
}
