package main

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const sessionCookie = "__Host-vault_session"
const sessionAge = 12 * time.Hour

func bearerDigest(r *http.Request) []byte {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" || len(token) > 512 {
		return nil
	}
	digest := sha256.Sum256([]byte(token))
	return digest[:]
}

func sessionDigest(r *http.Request) []byte {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || len(cookie.Value) != 43 {
		return nil
	}
	hash := sha256.Sum256([]byte(cookie.Value))
	return hash[:]
}

func setSessionCookie(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: value, Path: "/", MaxAge: age,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
}

func (s service) startSession(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Vault-Session") != "1" {
		fail(w, 403, "Abra o painel para iniciar a sessão.")
		return
	}
	digest := bearerDigest(r)
	if digest == nil {
		fail(w, 401, "Informe um token válido.")
		return
	}
	profile, err := s.profile(r, digest)
	if tokenError(w, err) {
		return
	}

	value := base64.RawURLEncoding.EncodeToString(randBytes())
	hash := sha256.Sum256([]byte(value))
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		storageError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), `DELETE FROM browser_sessions WHERE expires<=now() OR digest=$1`, sessionDigest(r)); err != nil {
		storageError(w, err)
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO browser_sessions(digest,credential_digest,expires) VALUES($1,$2,$3)`, hash[:], digest, time.Now().Add(sessionAge)); err != nil {
		storageError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		storageError(w, err)
		return
	}
	setSessionCookie(w, value, int(sessionAge.Seconds()))
	reply(w, 200, profile)
}

func (s service) endSession(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Vault-Session") != "1" {
		fail(w, 403, "Solicitação de sessão inválida.")
		return
	}
	if digest := sessionDigest(r); digest != nil {
		if _, err := s.db.Exec(r.Context(), `DELETE FROM browser_sessions WHERE digest=$1`, digest); err != nil {
			storageError(w, err)
			return
		}
	}
	setSessionCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (s service) requestDigest(r *http.Request) []byte {
	if r.Header.Get("Authorization") != "" {
		return bearerDigest(r)
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("X-Vault-Session") != "1" {
		return nil
	}
	if cookie := sessionDigest(r); cookie != nil {
		var digest []byte
		if err := s.db.QueryRow(r.Context(), `SELECT credential_digest FROM browser_sessions WHERE digest=$1 AND expires>now()`, cookie).Scan(&digest); err == nil {
			return digest
		}
	}
	return nil
}

type viewer struct {
	Role    string   `json:"role"`
	Label   string   `json:"label"`
	Sector  string   `json:"sector,omitempty"`
	Sectors []string `json:"sectors,omitempty"`
}

func (s service) profile(r *http.Request, digest []byte) (viewer, error) {
	if s.isAdmin(digest) {
		return viewer{Role: "admin", Label: "Administrador"}, nil
	}
	if digest == nil {
		return viewer{}, pgx.ErrNoRows
	}
	profile := viewer{Role: "member"}
	err := s.db.QueryRow(r.Context(), `SELECT m.label,ARRAY(SELECT sc.label FROM sectors sc
  WHERE sc.id IN (`+memberSectorIDs+`) ORDER BY sc.label,sc.id)
  FROM tokens t JOIN members m ON m.id=t.member`+activeToken, digest).Scan(&profile.Label, &profile.Sectors)
	if len(profile.Sectors) > 0 {
		profile.Sector = profile.Sectors[0]
	}
	return profile, err
}
