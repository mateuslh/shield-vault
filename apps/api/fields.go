package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
)

func (s service) secret(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Kind   string             `json:"kind"`
		Value  *string            `json:"value"`
		Fields map[string]*string `json:"fields"`
	}
	if !decode(w, r, &input) {
		return
	}
	if !slug.MatchString(input.Kind) || (input.Value == nil) == (input.Fields == nil) {
		fail(w, 400, "Informe o tipo e um valor ou um conjunto de campos.")
		return
	}

	vault, name := r.PathValue("vault"), r.PathValue("name")
	aad := []byte(vault + "/" + name)
	const insert = `INSERT INTO secrets(vault,name,kind,payload,published,field_names) VALUES($1,$2,$3,$4,false,$5)`
	const onConflict = `ON CONFLICT(vault,name) DO UPDATE SET kind=EXCLUDED.kind,payload=EXCLUDED.payload,field_names=EXCLUDED.field_names`

	if input.Value != nil {
		if !validFieldValue(*input.Value) {
			fail(w, 400, "Informe um valor de até 8192 bytes.")
			return
		}
		payload := s.cipher.Seal(nil, nil, []byte(*input.Value), aad)
		s.saveRecord(w, r, insert, onConflict, vault, name, input.Kind, payload, []string(nil))
		return
	}

	if len(input.Fields) < 1 || len(input.Fields) > 20 {
		fail(w, 400, "Informe entre 1 e 20 campos.")
		return
	}
	names := make([]string, 0, len(input.Fields))
	fields := make(map[string]string, len(input.Fields))
	for key, value := range input.Fields {
		if !slug.MatchString(key) || (value != nil && !validFieldValue(*value)) {
			fail(w, 400, "Use nomes válidos e valores de até 8192 bytes por campo.")
			return
		}
		names = append(names, key)
		if value != nil {
			fields[key] = *value
		}
	}
	slices.Sort(names)
	if len(fields) == len(names) {
		payload, ok := s.sealFields(w, fields, aad)
		if ok {
			s.saveRecord(w, r, insert, onConflict, vault, name, input.Kind, payload, names)
		}
		return
	}
	if r.Header.Get("If-None-Match") == "*" {
		fail(w, 400, "Preencha os valores de todos os campos novos.")
		return
	}

	// Lock the record before reading values that the editor requested to retain.
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		storageError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	var payload []byte
	var structured bool
	err = tx.QueryRow(r.Context(), `SELECT payload,field_names IS NOT NULL FROM secrets WHERE vault=$1 AND name=$2 FOR UPDATE`, vault, name).Scan(&payload, &structured)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 404, "Credencial indisponível.")
		return
	}
	if err != nil {
		storageError(w, err)
		return
	}
	plaintext, err := s.cipher.Open(nil, nil, payload, aad)
	if err != nil {
		storageError(w, err)
		return
	}
	previous := map[string]string{"value": string(plaintext)}
	if structured {
		previous = nil
		if err := json.Unmarshal(plaintext, &previous); err != nil {
			storageError(w, err)
			return
		}
	}
	for key, value := range input.Fields {
		if value != nil {
			continue
		}
		retained, ok := previous[key]
		if !ok {
			fail(w, 409, "Um campo mudou desde que você abriu o editor. Reabra a credencial e tente novamente.")
			return
		}
		fields[key] = retained
	}
	payload, ok := s.sealFields(w, fields, aad)
	if !ok {
		return
	}
	if _, err := tx.Exec(r.Context(), `UPDATE secrets SET kind=$3,payload=$4,field_names=$5 WHERE vault=$1 AND name=$2`, vault, name, input.Kind, payload, names); err != nil {
		storageError(w, err)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		storageError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validFieldValue(value string) bool { return len(value) > 0 && len(value) <= 8192 }

func (s service) sealFields(w http.ResponseWriter, fields map[string]string, aad []byte) ([]byte, bool) {
	body, err := json.Marshal(fields)
	if err != nil {
		storageError(w, err)
		return nil, false
	}
	if len(body) > 64<<10 {
		fail(w, 400, "A credencial excede o limite total de 64 KiB.")
		return nil, false
	}
	return s.cipher.Seal(nil, nil, body, aad), true
}
