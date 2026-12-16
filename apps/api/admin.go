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
			for _, key := range []string{"vault", "name", "member", "sector", "field"} {
				if value := r.PathValue(key); value != "" && !slug.MatchString(value) {
					fail(w, 400, "Identificador inválido.")
					return
				}
			}
			handler(w, r)
		})
	}
	handle("GET /v1/admin/state", s.state)
	handle("PUT /v1/admin/member-vault-grants/{member}/{vault}", func(w http.ResponseWriter, r *http.Request) {
		s.change(w, r, false, `INSERT INTO vault_member_grants(member,vault) VALUES($1,$2) ON CONFLICT DO NOTHING`, r.PathValue("member"), r.PathValue("vault"))
	})
	handle("DELETE /v1/admin/member-vault-grants/{member}/{vault}", func(w http.ResponseWriter, r *http.Request) {
		s.change(w, r, false, `DELETE FROM vault_member_grants WHERE member=$1 AND vault=$2`, r.PathValue("member"), r.PathValue("vault"))
	})
	handle("PUT /v1/admin/sector-vault-grants/{sector}/{vault}", func(w http.ResponseWriter, r *http.Request) {
		s.change(w, r, false, `INSERT INTO vault_sector_grants(sector,vault) VALUES($1,$2) ON CONFLICT DO NOTHING`, r.PathValue("sector"), r.PathValue("vault"))
	})
	handle("DELETE /v1/admin/sector-vault-grants/{sector}/{vault}", func(w http.ResponseWriter, r *http.Request) {
		s.change(w, r, false, `DELETE FROM vault_sector_grants WHERE sector=$1 AND vault=$2`, r.PathValue("sector"), r.PathValue("vault"))
	})
	handle("GET /v1/admin/browse/{resource}", s.browse)
	handle("GET /v1/admin/secrets/{vault}/{name}/fields", s.adminFields)
	handle("PUT /v1/admin/secrets/{vault}/{name}/fields/{field}", s.changeField)
	handle("DELETE /v1/admin/secrets/{vault}/{name}/fields/{field}", s.changeField)
	handle("PUT /v1/admin/vaults/{vault}", s.vault)
	handle("POST /v1/admin/vaults/{vault}/publish", s.publishBatch)
	handle("PUT /v1/admin/secrets/{vault}/{name}", s.secret)
	handle("PATCH /v1/admin/secrets/{vault}/{name}", s.publish)
	handle("PUT /v1/admin/members/{member}", s.member)
	handle("PUT /v1/admin/sectors/{sector}", s.sector)
	handle("DELETE /v1/admin/sectors/{sector}", func(w http.ResponseWriter, r *http.Request) {
		s.change(w, r, true, `DELETE FROM sectors WHERE id=$1`, r.PathValue("sector"))
	})
	handle("PUT /v1/admin/sector-grants/{sector}/{vault}/{name}", func(w http.ResponseWriter, r *http.Request) {
		s.change(w, r, false, `INSERT INTO sector_grants(sector,vault,name) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, r.PathValue("sector"), r.PathValue("vault"), r.PathValue("name"))
	})
	handle("DELETE /v1/admin/sector-grants/{sector}/{vault}/{name}", func(w http.ResponseWriter, r *http.Request) {
		s.change(w, r, false, `DELETE FROM sector_grants WHERE sector=$1 AND vault=$2 AND name=$3`, r.PathValue("sector"), r.PathValue("vault"), r.PathValue("name"))
	})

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
 'secrets', (SELECT coalesce(json_agg(x ORDER BY vault,name),'[]') FROM (SELECT vault,name,kind,published,field_names FROM secrets) x),
 'members', (SELECT coalesce(json_agg(m ORDER BY id),'[]') FROM (
   SELECT m.*, t.expires, t.member IS NOT NULL AS has_token, ARRAY(`+memberSectorIDs+`) AS sectors FROM members m LEFT JOIN tokens t ON t.member=m.id) m),
 'grants', (SELECT coalesce(json_agg(g ORDER BY member,vault,name),'[]') FROM grants g),
 'sectors', (SELECT coalesce(json_agg(s ORDER BY label,id),'[]') FROM sectors s),
 'sector_grants', (SELECT coalesce(json_agg(sg ORDER BY sector,vault,name),'[]') FROM sector_grants sg),
 'member_vault_grants', (SELECT coalesce(json_agg(vg ORDER BY member,vault),'[]') FROM vault_member_grants vg),
 'sector_vault_grants', (SELECT coalesce(json_agg(vg ORDER BY sector,vault),'[]') FROM vault_sector_grants vg)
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
func (s service) publish(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Published *bool   `json:"published"`
		Kind      *string `json:"kind"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Published == nil && input.Kind == nil {
		fail(w, 400, "Informe a publicação ou o tipo.")
		return
	}
	if input.Kind != nil && !slug.MatchString(*input.Kind) {
		fail(w, 400, "Tipo inválido.")
		return
	}
	s.change(w, r, true, `UPDATE secrets SET published=coalesce($3,published),kind=coalesce($4,kind) WHERE vault=$1 AND name=$2`,
		r.PathValue("vault"), r.PathValue("name"), input.Published, input.Kind)
}

func (s service) publishBatch(w http.ResponseWriter, r *http.Request) {
	var input struct {
		All   bool     `json:"all"`
		Names []string `json:"names"`
	}
	if !decode(w, r, &input) {
		return
	}
	if (input.All && input.Names != nil) || (!input.All && (len(input.Names) == 0 || len(input.Names) > 1000)) {
		fail(w, 400, "Selecione até 1000 credenciais ou todos os rascunhos do cofre.")
		return
	}
	seen := make(map[string]bool, len(input.Names))
	for _, name := range input.Names {
		if !slug.MatchString(name) || seen[name] {
			fail(w, 400, "Informe identificadores válidos e únicos.")
			return
		}
		seen[name] = true
	}
	var exists, complete bool
	var published int
	err := s.db.QueryRow(r.Context(), `
  WITH scope AS (
    SELECT EXISTS(SELECT 1 FROM vaults WHERE id=$1) AS vault_exists,
      ($2::text[] IS NULL OR (SELECT count(*) FROM secrets WHERE vault=$1 AND name=ANY($2))=cardinality($2)) AS all_present
  ), updated AS (
    UPDATE secrets s SET published=true FROM scope
    WHERE scope.vault_exists AND scope.all_present AND s.vault=$1 AND NOT s.published
      AND ($2 IS NULL OR s.name=ANY($2))
    RETURNING 1
  )
  SELECT vault_exists,all_present,(SELECT count(*) FROM updated) FROM scope
 `, r.PathValue("vault"), input.Names).Scan(&exists, &complete, &published)
	if err != nil {
		storageError(w, err)
		return
	}
	if !exists {
		fail(w, 404, "Cofre indisponível.")
		return
	}
	if !complete {
		fail(w, 409, "A seleção mudou. Atualize a lista e selecione novamente.")
		return
	}
	reply(w, 200, map[string]int{"published": published})
}

func (s service) member(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Label   string   `json:"label"`
		Sector  *string  `json:"sector"`
		Sectors []string `json:"sectors"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.Label = strings.TrimSpace(input.Label)
	if input.Label == "" || len(input.Label) > 160 {
		fail(w, 400, "Informe um nome de até 160 bytes.")
		return
	}
	id := r.PathValue("member")
	if input.Sector != nil {
		if input.Sectors != nil {
			fail(w, 400, "Envie apenas sector ou sectors.")
			return
		}
		input.Sectors = []string{}
		if *input.Sector != "" {
			input.Sectors = append(input.Sectors, *input.Sector)
		}
	}
	if input.Sectors == nil {
		s.saveRecord(w, r, `INSERT INTO members(id,label) VALUES($1,$2)`,
			`ON CONFLICT(id) DO UPDATE SET label=EXCLUDED.label`, id, input.Label)
		return
	}
	if len(input.Sectors) > 1000 {
		fail(w, 400, "Selecione até 1000 setores.")
		return
	}
	seen := make(map[string]bool, len(input.Sectors))
	for _, sector := range input.Sectors {
		if !slug.MatchString(sector) || seen[sector] {
			fail(w, 400, "Informe setores válidos e únicos.")
			return
		}
		seen[sector] = true
	}
	var primary *string
	var extra []string
	if len(input.Sectors) > 0 {
		primary = &input.Sectors[0]
		extra = input.Sectors[1:]
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		storageError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	const insert = `INSERT INTO members(id,label,sector) VALUES($1,$2,$3)`
	conflict := `ON CONFLICT(id) DO UPDATE SET label=EXCLUDED.label,sector=EXCLUDED.sector`
	if r.Header.Get("If-None-Match") == "*" {
		conflict = `ON CONFLICT(id) DO NOTHING`
	}
	result, err := tx.Exec(r.Context(), insert+" "+conflict, id, input.Label, primary)
	if err != nil {
		storageError(w, err)
		return
	}
	if result.RowsAffected() == 0 {
		fail(w, 412, "Este identificador já está em uso.")
		return
	}
	if _, err = tx.Exec(r.Context(), `DELETE FROM member_sectors WHERE member=$1`, id); err != nil {
		storageError(w, err)
		return
	}
	if len(extra) > 0 {
		if _, err = tx.Exec(r.Context(), `INSERT INTO member_sectors(member,sector) SELECT $1,unnest($2::text[])`, id, extra); err != nil {
			storageError(w, err)
			return
		}
	}
	if err = tx.Commit(r.Context()); err != nil {
		storageError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s service) sector(w http.ResponseWriter, r *http.Request) {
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
	s.saveRecord(w, r, `INSERT INTO sectors(id,label) VALUES($1,$2)`,
		`ON CONFLICT(id) DO UPDATE SET label=EXCLUDED.label`, r.PathValue("sector"), input.Label)
}

func (s service) issue(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Hours     *int `json:"hours"`
		Permanent bool `json:"permanent"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Permanent {
		if input.Hours != nil {
			fail(w, 400, "Escolha entre validade em horas e token sem expiração.")
			return
		}
	} else if input.Hours == nil || *input.Hours < 1 || *input.Hours > 2160 {
		fail(w, 400, "Informe uma validade de 1 a 2160 horas ou selecione Sem expiração.")
		return
	}
	token := "sv_" + base64.RawURLEncoding.EncodeToString(randBytes())
	digest := sha256.Sum256([]byte(token))
	var expires *string
	err := s.db.QueryRow(r.Context(), `INSERT INTO tokens(digest,member,expires)
 VALUES($1,$2,CASE WHEN $3::integer IS NOT NULL THEN now()+make_interval(hours => $3) END)
 ON CONFLICT(member) DO UPDATE SET digest=EXCLUDED.digest,expires=EXCLUDED.expires
 RETURNING expires::text`, digest[:], r.PathValue("member"), input.Hours).Scan(&expires)
	if err != nil {
		storageError(w, err)
		return
	}
	reply(w, 201, struct {
		Token   string  `json:"token"`
		Expires *string `json:"expires"`
	}{token, expires})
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
