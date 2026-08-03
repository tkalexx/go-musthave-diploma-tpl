package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/tkalexx/internal/auth"
	"github.com/tkalexx/internal/models"
	"github.com/tkalexx/internal/storage"
)

// Register регистрирует пользователя и сразу аутентифицирует его
func (a *API) Register(w http.ResponseWriter, r *http.Request) {
	var creds models.Credentials
	if err := decodeJSON(r, &creds); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	creds.Login = strings.TrimSpace(creds.Login)
	if creds.Login == "" || creds.Password == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	hash, err := auth.HashPassword(creds.Password)
	if err != nil {
		a.internalError(w, err, "hash password")
		return
	}

	userID, err := a.store.CreateUser(r.Context(), creds.Login, hash)
	if errors.Is(err, storage.ErrLoginTaken) {
		http.Error(w, "login already taken", http.StatusConflict)
		return
	}
	if err != nil {
		a.internalError(w, err, "create user")
		return
	}

	token, err := a.tokens.Create(userID, creds.Login)
	if err != nil {
		a.internalError(w, err, "create token")
		return
	}
	a.setAuthCookie(w, token)
	w.WriteHeader(http.StatusOK)
}

// Login аутентифицирует пользователя по логину и паролю
func (a *API) Login(w http.ResponseWriter, r *http.Request) {
	var creds models.Credentials
	if err := decodeJSON(r, &creds); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	creds.Login = strings.TrimSpace(creds.Login)
	if creds.Login == "" || creds.Password == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	user, err := a.store.GetUserByLogin(r.Context(), creds.Login)
	if errors.Is(err, storage.ErrUserNotFound) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if err != nil {
		a.internalError(w, err, "get user by login")
		return
	}
	if !auth.CheckPassword(user.PasswordHash, creds.Password) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	token, err := a.tokens.Create(user.ID, user.Login)
	if err != nil {
		a.internalError(w, err, "create token")
		return
	}
	a.setAuthCookie(w, token)
	w.WriteHeader(http.StatusOK)
}
