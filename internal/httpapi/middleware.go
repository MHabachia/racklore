package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"runtime/debug"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"racklore/internal/auth"
	"racklore/internal/problem"
)

const sessionCookie = "racklore_session"

type ctxKey struct{}

// request sind die Angaben zur Anfrage, die Handler über den Kontext erhalten.
type request struct {
	ip     netip.Addr
	secure bool   // Browser spricht HTTPS, direkt oder über den Proxy
	token  string // Sitzung
	user   *auth.User
	api    *auth.APIToken // gesetzt bei Anmeldung per API-Token
}

func requestFrom(ctx context.Context) request {
	r, _ := ctx.Value(ctxKey{}).(request)
	return r
}

// identify ermittelt Client-Adresse und Schema. Weitergereichte Angaben zählen nur,
// wenn die Verbindung von einem vertrauten Proxy kommt.
func (s *Server) identify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := request{secure: r.TLS != nil || strings.HasPrefix(s.cfg.BaseURL, "https://")}
		if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
			info.ip = ap.Addr().Unmap()
		}
		if s.trusted(info.ip) {
			if r.Header.Get("X-Forwarded-Proto") == "https" {
				info.secure = true
			}
			// Von rechts nach links: Der erste nicht vertraute Eintrag ist der echte Client.
			// Weiter links stehende Werte kann der Client selbst gesetzt haben.
			hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
			for i := len(hops) - 1; i >= 0; i-- {
				ip, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
				if err != nil {
					break
				}
				info.ip = ip.Unmap()
				if !s.trusted(info.ip) {
					break
				}
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, info)))
	})
}

func (s *Server) trusted(ip netip.Addr) bool {
	for _, p := range s.cfg.TrustedProxies {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if header := r.Header.Get("Authorization"); header != "" {
			s.authenticateToken(w, r, header, next)
			return
		}
		c, err := r.Cookie(sessionCookie)
		if err != nil || c.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		u, err := s.auth.Authenticate(r.Context(), c.Value)
		if errors.Is(err, problem.ErrNotFound) {
			next.ServeHTTP(w, r)
			return
		}
		if err != nil {
			s.log.Error("sitzung prüfen", "fehler", err)
			writeProblem(w, http.StatusInternalServerError)
			return
		}
		info := requestFrom(r.Context())
		info.token, info.user = c.Value, &u
		if expires, renewed, err := s.auth.Renew(r.Context(), c.Value); err != nil {
			s.log.Warn("sitzung verlängern", "fehler", err)
		} else if renewed {
			http.SetCookie(w, newCookie(info, c.Value, expires))
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, info)))
	})
}

// authenticateToken wertet nur das Token aus. Ein zugleich gesendetes Cookie zählt nicht.
func (s *Server) authenticateToken(w http.ResponseWriter, r *http.Request, header string, next http.Handler) {
	scheme, plain, _ := strings.Cut(header, " ")
	if !strings.EqualFold(scheme, "Bearer") {
		// Etwa die Basisanmeldung eines vorgeschalteten Proxys: für uns ohne Bedeutung.
		r = r.Clone(r.Context())
		r.Header.Del("Authorization")
		s.authenticate(next).ServeHTTP(w, r)
		return
	}
	u, token, err := s.auth.AuthenticateToken(r.Context(), strings.TrimSpace(plain))
	if errors.Is(err, problem.ErrNotFound) {
		next.ServeHTTP(w, r)
		return
	}
	if err != nil {
		s.log.Error("api-token prüfen", "fehler", err)
		writeProblem(w, http.StatusInternalServerError)
		return
	}
	info := requestFrom(r.Context())
	info.user, info.api = &u, &token
	next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, info)))
}

func newCookie(info request, token string, expires time.Time) *http.Cookie {
	c := &http.Cookie{Name: sessionCookie, Value: token, Path: "/", Expires: expires,
		HttpOnly: true, Secure: info.secure, SameSite: http.SameSiteLaxMode}
	if token == "" {
		c.MaxAge = -1
	}
	return c
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.log.Error("absturz in anfrage", "pfad", loggedPath(r.URL.Path), "fehler", v, "stack", string(debug.Stack()))
				if ww.Status() == 0 {
					writeProblem(ww, http.StatusInternalServerError)
				}
			}
			level := slog.LevelInfo
			if !strings.HasPrefix(r.URL.Path, "/api/") {
				level = slog.LevelDebug
			}
			// Nur der Pfad: Abfrageparameter können vertrauliche Suchbegriffe enthalten.
			s.log.Log(r.Context(), level, "anfrage", "methode", r.Method, "pfad", loggedPath(r.URL.Path),
				"status", ww.Status(), "ms", time.Since(start).Milliseconds(), "ip", requestFrom(r.Context()).ip)
		}()
		next.ServeHTTP(ww, r)
	})
}

// loggedPath schwärzt Freigabelinks: Wer das Protokoll liest, könnte sie sonst öffnen.
func loggedPath(path string) string {
	for _, base := range []string{prefix + "/share/", "/s/"} {
		if rest, ok := strings.CutPrefix(path, base); ok {
			_, tail, more := strings.Cut(rest, "/")
			if more {
				return base + "***/" + tail
			}
			return base + "***"
		}
	}
	return path
}

// compress lässt Dateiinhalte aus: Teilabrufe beziehen sich auf die unveränderten Bytes.
func compress(next http.Handler) http.Handler {
	compressed := middleware.Compress(5)(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, prefix+"/files/") && strings.HasSuffix(r.URL.Path, "/content") || strings.HasPrefix(r.URL.Path, prefix+"/share/") && strings.Contains(r.URL.Path, "/files/") {
			next.ServeHTTP(w, r)
			return
		}
		compressed.ServeHTTP(w, r)
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", s.csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}
