package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
)

func (a *application) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := a.cfg.AllowedOrigin
		if origin == "" {
			origin = "*"
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-API-Key")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *application) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokenString := bearerToken(r.Header.Get("Authorization"))
		if tokenString == "" {
			errorJSON(w, http.StatusUnauthorized, "missing bearer token")
			return
		}

		claims := &accountClaims{}
		token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
			return []byte(a.cfg.JWTSecret), nil
		})
		if err != nil || !token.Valid {
			errorJSON(w, http.StatusUnauthorized, "invalid bearer token")
			return
		}

		ctx := context.WithValue(r.Context(), accountContextKey, accountContext{
			ID:      claims.AccountID,
			Email:   claims.Email,
			IsAdmin: a.isAdminEmail(claims.Email),
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (a *application) adminMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		acc, ok := accountFromContext(r.Context())
		if !ok || !acc.IsAdmin {
			errorJSON(w, http.StatusForbidden, "admin access required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *application) apiKeyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		plain := strings.TrimSpace(r.Header.Get("X-API-Key"))
		if plain == "" {
			plain = bearerToken(r.Header.Get("Authorization"))
		}
		if plain == "" {
			errorJSON(w, http.StatusUnauthorized, "missing api key")
			return
		}

		keyCtx, err := a.authenticateAPIKey(r.Context(), plain)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, pgx.ErrNoRows) {
				errorJSON(w, http.StatusUnauthorized, "invalid api key")
				return
			}
			if strings.Contains(err.Error(), "inactive") {
				errorJSON(w, http.StatusPaymentRequired, err.Error())
				return
			}
			errorJSON(w, http.StatusInternalServerError, "failed to verify api key")
			return
		}

		ctx := context.WithValue(r.Context(), apiKeyContextKey, keyCtx)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
