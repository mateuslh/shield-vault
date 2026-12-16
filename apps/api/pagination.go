package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

type pageRequest struct {
	Search string
	Offset int
	Limit  int
}

func requestedPage(w http.ResponseWriter, r *http.Request) (pageRequest, bool) {
	q := r.URL.Query()
	p := pageRequest{Search: strings.TrimSpace(q.Get("q")), Limit: 20}
	if len(p.Search) > 256 {
		fail(w, 400, "Busca muito longa.")
		return p, false
	}
	var err error
	if value := q.Get("offset"); value != "" {
		p.Offset, err = strconv.Atoi(value)
	}
	if err != nil || p.Offset < 0 {
		fail(w, 400, "Página inválida.")
		return p, false
	}
	if value := q.Get("limit"); value != "" {
		p.Limit, err = strconv.Atoi(value)
	}
	if err != nil || p.Limit < 1 || p.Limit > 100 {
		fail(w, 400, "O limite precisa estar entre 1 e 100.")
		return p, false
	}
	return p, true
}

type pageResult struct {
	Items []json.RawMessage `json:"items"`
	More  bool              `json:"more"`
}

func replyPage(w http.ResponseWriter, p pageRequest, items []json.RawMessage) {
	if items == nil {
		items = []json.RawMessage{}
	}
	more := len(items) > p.Limit
	if more {
		items = items[:p.Limit]
	}
	reply(w, 200, pageResult{items, more})
}

// SQL fragments and sort expressions are selected by handlers, never by the request.
func (s service) queryPage(w http.ResponseWriter, r *http.Request, p pageRequest, query, order string, args ...any) {
	sql := `SELECT to_jsonb(i) FROM (` + query + `) i ORDER BY ` + order + ` LIMIT $2 OFFSET $3`
	params := append([]any{p.Search, p.Limit + 1, p.Offset}, args...)
	rows, err := s.db.Query(r.Context(), sql, params...)
	if err != nil {
		storageError(w, err)
		return
	}
	items, err := pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
	if err != nil {
		storageError(w, err)
		return
	}
	replyPage(w, p, items)
}

func (s service) browse(w http.ResponseWriter, r *http.Request) {
	p, ok := requestedPage(w, r)
	if !ok {
		return
	}
	switch r.PathValue("resource") {
	case "vaults":
		s.queryPage(w, r, p, `SELECT v.*, (SELECT count(*) FROM secrets x WHERE x.vault=v.id) AS credential_count
    FROM vaults v WHERE strpos(lower(concat_ws(' ',v.id,v.description)),lower($1))>0`, "id")
	case "credentials":
		s.queryPage(w, r, p, `SELECT x.vault,x.name,x.kind,x.published,coalesce(cardinality(x.field_names),1) AS field_count
    FROM secrets x WHERE x.vault=$4 AND strpos(lower(concat_ws(' ',x.name,x.kind)),lower($1))>0`, "name", r.URL.Query().Get("vault"))
	case "members":
		s.queryPage(w, r, p, `SELECT m.id,m.label,t.expires,t.member IS NOT NULL AS has_token,
    ARRAY(SELECT sc.id FROM sectors sc WHERE sc.id IN (`+memberSectorIDs+`) ORDER BY sc.label,sc.id) AS sectors,
    ARRAY(SELECT sc.label FROM sectors sc WHERE sc.id IN (`+memberSectorIDs+`) ORDER BY sc.label,sc.id) AS sector_labels,
    (SELECT count(*) FROM grants g WHERE g.member=m.id) AS direct_count,
    (SELECT count(*) FROM vault_member_grants vg WHERE vg.member=m.id) AS vault_count
    FROM members m LEFT JOIN tokens t ON t.member=m.id WHERE
    strpos(lower(concat_ws(' ',m.id,m.label)),lower($1))>0 OR EXISTS
    (SELECT 1 FROM sectors sc WHERE sc.id IN (`+memberSectorIDs+`) AND strpos(lower(sc.label),lower($1))>0)`,
			"label,id")
	case "sectors":
		s.queryPage(w, r, p, `SELECT sc.*,
    (SELECT count(*) FROM members m WHERE m.sector=sc.id)+(SELECT count(*) FROM member_sectors ms WHERE ms.sector=sc.id) AS member_count,
    (SELECT count(*) FROM sector_grants sg WHERE sg.sector=sc.id) AS credential_count,
    (SELECT count(*) FROM vault_sector_grants vg WHERE vg.sector=sc.id) AS vault_count
    FROM sectors sc WHERE strpos(lower(concat_ws(' ',sc.id,sc.label)),lower($1))>0`, "label,id")
	case "permissions":
		s.permissionPage(w, r, p)
	case "permission-vaults":
		s.permissionVaults(w, r, p)
	default:
		fail(w, 404, "Catálogo indisponível.")
	}
}

func (s service) permissionVaults(w http.ResponseWriter, r *http.Request, p pageRequest) {
	scope, id := r.URL.Query().Get("scope"), r.URL.Query().Get("id")
	if !slug.MatchString(id) {
		fail(w, 400, "Identificador inválido.")
		return
	}
	const match = ` WHERE strpos(lower(concat_ws(' ',v.id,v.description)),lower($1))>0`
	switch scope {
	case "member":
		s.queryPage(w, r, p, `SELECT v.id,v.description,
   (SELECT count(*) FROM secrets x WHERE x.vault=v.id) AS credential_count,
   (SELECT count(*) FROM grants g WHERE g.member=m.id AND g.vault=v.id) AS selected_count,
   `+directVaultAccess("v.id")+` AS granted, `+inheritedVaultAccess("v.id")+` AS inherited
   FROM vaults v JOIN members m ON m.id=$4`+match, "id", id)
	case "sector":
		s.queryPage(w, r, p, `SELECT v.id,v.description,
   (SELECT count(*) FROM secrets x WHERE x.vault=v.id) AS credential_count,
   (SELECT count(*) FROM sector_grants sg WHERE sg.sector=sc.id AND sg.vault=v.id) AS selected_count,
   EXISTS (SELECT 1 FROM vault_sector_grants vg WHERE vg.sector=sc.id AND vg.vault=v.id) AS granted
   FROM vaults v JOIN sectors sc ON sc.id=$4`+match, "id", id)
	default:
		fail(w, 400, "Escopo inválido.")
	}
}

func (s service) permissionPage(w http.ResponseWriter, r *http.Request, p pageRequest) {
	scope, id, vault := r.URL.Query().Get("scope"), r.URL.Query().Get("id"), r.URL.Query().Get("vault")
	if !slug.MatchString(id) || (vault != "" && !slug.MatchString(vault)) {
		fail(w, 400, "Identificador inválido.")
		return
	}
	const match = ` WHERE ($5='' OR x.vault=$5) AND strpos(lower(concat_ws(' ',x.vault,x.name,x.kind)),lower($1))>0`
	switch scope {
	case "member":
		s.queryPage(w, r, p, `SELECT x.vault,x.name,x.published,
   EXISTS (SELECT 1 FROM grants g WHERE g.member=m.id AND g.vault=x.vault AND g.name=x.name) AS granted,
   (`+inheritedVaultAccess("x.vault")+` OR EXISTS (SELECT 1 FROM sector_grants sg WHERE sg.sector IN (`+memberSectorIDs+`) AND sg.vault=x.vault AND sg.name=x.name)) AS inherited,
   (`+directVaultAccess("x.vault")+` OR `+inheritedVaultAccess("x.vault")+`) AS via_vault
   FROM secrets x JOIN members m ON m.id=$4`+match, "vault,name", id, vault)
	case "sector":
		s.queryPage(w, r, p, `SELECT x.vault,x.name,x.published,
   EXISTS (SELECT 1 FROM sector_grants sg WHERE sg.sector=sc.id AND sg.vault=x.vault AND sg.name=x.name) AS granted,
   EXISTS (SELECT 1 FROM vault_sector_grants vg WHERE vg.sector=sc.id AND vg.vault=x.vault) AS via_vault
   FROM secrets x JOIN sectors sc ON sc.id=$4`+match, "vault,name", id, vault)
	default:
		fail(w, 400, "Escopo inválido.")
	}
}

const visibleCredentials = `SELECT x.vault,x.name,x.kind,x.field_names FROM (
 SELECT vault,name FROM grants WHERE member=m.id
 UNION
 SELECT vault,name FROM sector_grants WHERE sector IN (` + memberSectorIDs + `)
 UNION
 SELECT x.vault,x.name FROM secrets x JOIN (
  SELECT vault FROM vault_member_grants WHERE member=m.id
  UNION
  SELECT vault FROM vault_sector_grants WHERE sector IN (` + memberSectorIDs + `)
 ) whole USING(vault) WHERE x.published
 ) visible JOIN secrets x USING(vault,name) WHERE x.published`

func (s service) catalog(w http.ResponseWriter, r *http.Request) {
	digest := s.collaborator(w, r)
	if digest == nil {
		return
	}
	p, ok := requestedPage(w, r)
	if !ok {
		return
	}
	var items []json.RawMessage
	err := s.db.QueryRow(r.Context(), `SELECT ARRAY(SELECT to_jsonb(i) FROM (
  SELECT a.vault,a.name,a.kind,coalesce(cardinality(a.field_names),1) AS field_count
  FROM LATERAL (`+visibleCredentials+`) a
  WHERE strpos(lower(concat_ws(' ',a.vault,a.name,a.kind)),lower($2))>0
   AND ($5='' OR a.vault=$5)
  ORDER BY a.vault,a.name LIMIT $3 OFFSET $4
 ) i) FROM tokens t JOIN members m ON m.id=t.member`+activeToken,
		digest, p.Search, p.Limit+1, p.Offset, r.URL.Query().Get("vault")).Scan(&items)
	if tokenError(w, err) {
		return
	}
	replyPage(w, p, items)
}
