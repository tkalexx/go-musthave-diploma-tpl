package handlers

import (
	"net/http"

	"github.com/tkalexx/internal/middleware"
)

func (a *API) Router() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/user/register", a.Register)
	mux.HandleFunc("POST /api/user/login", a.Login)

	auth := middleware.Auth(a.tokens)
	mux.Handle("POST /api/user/orders", auth(http.HandlerFunc(a.UploadOrder)))
	mux.Handle("GET /api/user/orders", auth(http.HandlerFunc(a.ListOrders)))
	mux.Handle("GET /api/user/balance", auth(http.HandlerFunc(a.GetBalance)))
	mux.Handle("POST /api/user/balance/withdraw", auth(http.HandlerFunc(a.Withdraw)))
	mux.Handle("GET /api/user/withdrawals", auth(http.HandlerFunc(a.ListWithdrawals)))

	return middleware.Gzip(mux)
}
