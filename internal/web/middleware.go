package web

import (
	"context"
	"net/http"
	"net/url"

	"github.com/devinoctavian/gunungku/internal/auth"
)

type contextKey string

const claimsContextKey contextKey = "gunungku_claims"

func (a *App) nodeHeaderMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-GunungKu-Node", a.nodeName)
		next.ServeHTTP(w, r)
	})
}

func (a *App) optionalAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(auth.CookieName)
		if err == nil && cookie.Value != "" {
			if claims, verifyErr := auth.Verify(a.jwtSecret, cookie.Value, a.now()); verifyErr == nil {
				ctx := context.WithValue(r.Context(), claimsContextKey, claims)
				r = r.WithContext(ctx)
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) requireRole(allowedRoles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(allowedRoles))
	for _, role := range allowedRoles {
		allowed[role] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims := claimsFromContext(r.Context())
			if claims == nil {
				nextTarget := r.URL.RequestURI()
				http.Redirect(w, r, "/login?next="+url.QueryEscape(nextTarget), http.StatusSeeOther)
				return
			}
			if _, ok := allowed[claims.Role]; !ok {
				a.renderError(w, r, http.StatusForbidden, "Akses Ditolak", "Peran akun Anda tidak memiliki izin untuk membuka halaman ini.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func claimsFromContext(ctx context.Context) *auth.Claims {
	claims, _ := ctx.Value(claimsContextKey).(*auth.Claims)
	return claims
}
