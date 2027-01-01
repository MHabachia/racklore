// Package config liest und prüft die Umgebungsvariablen.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"racklore/internal/blob"
	"racklore/internal/secret"
)

type Config struct {
	Addr           string
	DataDir        string
	BaseURL        string // leer oder Schema und Host ohne abschließenden Schrägstrich
	TrustedProxies []netip.Prefix
	SessionTTL     time.Duration
	LogLevel       slog.Level
	MaxUpload      int64
	SecretKey      []byte // nil: Schlüsseldatei im Datenordner
	External       External
	OutboundAllow  []netip.Prefix // interne Netze, die Webhooks und Importe erreichen dürfen
	GotenbergURL   string         // optionaler Dienst für PDF-Dateien
	// PasswordManagerURL erscheint als Verweis, wenn jemand Zugangsdaten in eine Seite schreibt.
	PasswordManagerURL string
	TrashDays          int           // 0: nie automatisch leeren
	AuditDays          int           // 0: unbegrenzt aufbewahren
	ReviewDays         int           // 0: nicht an Prüfungen erinnern
	BackupEvery        time.Duration // 0: nicht automatisch sichern
	BackupKeep         int           // so viele automatische Sicherungen bleiben
	BackupDir          string
	DatabaseURL        string         // leer: SQLite im Datenordner
	S3                 *blob.S3Config // nil: Dateien im Datenordner
}

// Load meldet alle Fehler auf einmal, damit niemand sie einzeln suchen muss.
func Load(getenv func(string) string) (Config, error) {
	get := func(key, fallback string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return fallback
	}
	c := Config{
		Addr:    get("RACKLORE_ADDR", ":8080"),
		DataDir: get("RACKLORE_DATA_DIR", "/data"),
	}
	var errs []error

	if _, _, err := net.SplitHostPort(c.Addr); err != nil {
		errs = append(errs, fmt.Errorf("RACKLORE_ADDR: %w", err))
	}
	if raw := get("RACKLORE_BASE_URL", ""); raw != "" {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.Trim(u.Path, "/") != "" {
			errs = append(errs, fmt.Errorf("RACKLORE_BASE_URL: %q muss die Form https://wiki.example.org haben (kein Unterpfad)", raw))
		} else {
			c.BaseURL = u.Scheme + "://" + u.Host
		}
	}
	networks := func(key string) (out []netip.Prefix) {
		for _, raw := range strings.Split(get(key, ""), ",") {
			if raw = strings.TrimSpace(raw); raw == "" {
				continue
			}
			p, err := parsePrefix(raw)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %q ist weder Adresse noch Netz", key, raw))
				continue
			}
			out = append(out, p)
		}
		return out
	}
	days := func(key, fallback string) int {
		n, err := strconv.Atoi(get(key, fallback))
		if err != nil || n < 0 || n > 36500 {
			errs = append(errs, fmt.Errorf("%s: Anzahl Tage erwartet, 0 schaltet ab", key))
		}
		return n
	}
	c.TrustedProxies = networks("RACKLORE_TRUSTED_PROXIES")
	c.OutboundAllow = networks("RACKLORE_OUTBOUND_ALLOW")
	if c.GotenbergURL = get("RACKLORE_GOTENBERG_URL", ""); c.GotenbergURL != "" {
		if u, err := url.Parse(c.GotenbergURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, errors.New("RACKLORE_GOTENBERG_URL: http- oder https-Adresse erwartet"))
		}
	}
	if c.PasswordManagerURL = get("RACKLORE_PASSWORD_MANAGER_URL", ""); c.PasswordManagerURL != "" {
		if u, err := url.Parse(c.PasswordManagerURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			errs = append(errs, errors.New("RACKLORE_PASSWORD_MANAGER_URL: http- oder https-Adresse ohne Zugangsdaten erwartet"))
		}
	}
	if c.DatabaseURL = get("RACKLORE_DATABASE_URL", ""); c.DatabaseURL != "" {
		// Die Adresse enthält ein Passwort und gehört deshalb nicht in die Meldung.
		if u, err := url.Parse(c.DatabaseURL); err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" || strings.Trim(u.Path, "/") == "" {
			errs = append(errs, errors.New("RACKLORE_DATABASE_URL: Form postgres://benutzer:passwort@server:5432/datenbank erwartet"))
		}
	}
	c.ReviewDays = days("RACKLORE_REVIEW_DAYS", "180")
	c.TrashDays = days("RACKLORE_TRASH_DAYS", "0")
	c.AuditDays = days("RACKLORE_AUDIT_DAYS", "365")
	ttl, err := time.ParseDuration(get("RACKLORE_SESSION_TTL", "720h"))
	if err != nil || ttl < 5*time.Minute {
		errs = append(errs, errors.New("RACKLORE_SESSION_TTL: Dauer wie 720h erwartet, mindestens 5m"))
	}
	c.SessionTTL = ttl
	c.BackupEvery, err = time.ParseDuration(get("RACKLORE_BACKUP_EVERY", "24h"))
	if err != nil || c.BackupEvery != 0 && c.BackupEvery < time.Hour {
		errs = append(errs, errors.New("RACKLORE_BACKUP_EVERY: Dauer wie 24h erwartet, mindestens 1h; 0 schaltet ab"))
	}
	c.BackupKeep, err = strconv.Atoi(get("RACKLORE_BACKUP_KEEP", "7"))
	if err != nil || c.BackupKeep < 1 || c.BackupKeep > 1000 {
		errs = append(errs, errors.New("RACKLORE_BACKUP_KEEP: Anzahl von 1 bis 1000 erwartet"))
	}
	if c.BackupDir = get("RACKLORE_BACKUP_DIR", filepath.Join(c.DataDir, "backups")); !filepath.IsAbs(c.BackupDir) && filepath.IsAbs(c.DataDir) {
		errs = append(errs, errors.New("RACKLORE_BACKUP_DIR: vollständiger Pfad erwartet"))
	}
	if c.MaxUpload, err = parseBytes(get("RACKLORE_MAX_UPLOAD", "250MB")); err != nil {
		errs = append(errs, fmt.Errorf("RACKLORE_MAX_UPLOAD: %w", err))
	}
	if raw := get("RACKLORE_SECRET_KEY", ""); raw != "" {
		if c.SecretKey, err = secret.ParseKey(raw); err != nil {
			errs = append(errs, fmt.Errorf("RACKLORE_SECRET_KEY: %w", err))
		}
	}
	if c.External, err = loadExternal(get, c.BaseURL); err != nil {
		errs = append(errs, err)
	}
	if c.S3, err = loadS3(get); err != nil {
		errs = append(errs, err)
	}
	if err := c.LogLevel.UnmarshalText([]byte(get("RACKLORE_LOG_LEVEL", "info"))); err != nil {
		errs = append(errs, errors.New("RACKLORE_LOG_LEVEL: debug, info, warn oder error erwartet"))
	}
	return c, errors.Join(errs...)
}

func parseBytes(s string) (int64, error) {
	units := []struct {
		suffix string
		factor int64
	}{{"GB", 1e9}, {"MB", 1e6}, {"KB", 1e3}, {"B", 1}}
	upper := strings.ToUpper(s)
	for _, u := range units {
		if number, ok := strings.CutSuffix(upper, u.suffix); ok {
			n, err := strconv.ParseInt(strings.TrimSpace(number), 10, 64)
			if err != nil || n < 1 || n > 1e12/u.factor {
				break
			}
			return n * u.factor, nil
		}
	}
	return 0, fmt.Errorf("%q ist keine Größe wie 250MB oder 2GB", s)
}

func loadS3(get func(key, fallback string) string) (*blob.S3Config, error) {
	c := blob.S3Config{Endpoint: get("RACKLORE_S3_ENDPOINT", ""), Bucket: get("RACKLORE_S3_BUCKET", ""), Region: get("RACKLORE_S3_REGION", "us-east-1"),
		AccessKey: get("RACKLORE_S3_ACCESS_KEY", ""), SecretKey: get("RACKLORE_S3_SECRET_KEY", "")}
	if c.Endpoint == "" && c.Bucket == "" && c.AccessKey == "" && c.SecretKey == "" {
		return nil, nil
	}
	if c.Endpoint == "" || c.Bucket == "" || c.AccessKey == "" || c.SecretKey == "" {
		return nil, errors.New("RACKLORE_S3_*: ENDPOINT, BUCKET, ACCESS_KEY und SECRET_KEY gehören zusammen")
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.Trim(u.Path, "/") != "" {
		return nil, errors.New("RACKLORE_S3_ENDPOINT: Form https://s3.example.org erwartet")
	}
	return &c, nil
}

func parsePrefix(s string) (netip.Prefix, error) {
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		return p.Masked(), err
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	return a.Unmap().Prefix(a.Unmap().BitLen())
}
