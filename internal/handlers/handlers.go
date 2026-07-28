package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/tkalexx/internal/auth"
	"github.com/tkalexx/internal/storage"
)

type API struct {
	store  storage.Storage
	tokens *auth.TokenManager
}

func New(store storage.Storage, tokens *auth.TokenManager) *API {
	return &API{store: store, tokens: tokens}
}

func (a *API) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *API) setAuthCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Expires:  time.Now().Add(auth.TokenTTL),
	})
	w.Header().Set("Authorization", "Bearer "+token)
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	return dec.Decode(dst)
}

func readBody(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(io.LimitReader(r.Body, 1<<20))
}
