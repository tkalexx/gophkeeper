// Package middleware предоставляет HTTP-middleware сервера GophKeeper.
package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/tkalexx/gophkeeper/internal/server/auth"
)

type ctxKey int

const userCtxKey ctxKey = 1

// UserIDFromContext возвращает ID аутентифицированного пользователя из контекста.
func UserIDFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(userCtxKey).(string)
	return v, ok
}

// Auth возвращает middleware, проверяющий Bearer JWT.
func Auth(svc *auth.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			if h == "" || !strings.HasPrefix(h, "Bearer ") {
				http.Error(w, `{"error":"missing authorization"}`, http.StatusUnauthorized)
				return
			}
			token := strings.TrimPrefix(h, "Bearer ")
			claims, err := svc.ParseToken(token)
			if err != nil {
				http.Error(w, `{"error":"invalid token"}`, http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), userCtxKey, claims.UserID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
