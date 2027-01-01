// Racklore ist ein Wiki mit Inventar für Homelabs.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"racklore/internal/access"
	"racklore/internal/audit"
	"racklore/internal/auth"
	"racklore/internal/backup"
	"racklore/internal/blob"
	"racklore/internal/cable"
	"racklore/internal/config"
	"racklore/internal/discovery"
	"racklore/internal/entrytype"
	"racklore/internal/file"
	"racklore/internal/httpapi"
	"racklore/internal/inventory"
	"racklore/internal/library"
	"racklore/internal/monitor"
	"racklore/internal/node"
	"racklore/internal/notify"
	"racklore/internal/onboarding"
	"racklore/internal/outbound"
	"racklore/internal/relation"
	"racklore/internal/search"
	"racklore/internal/secret"
	"racklore/internal/share"
	"racklore/internal/social"
	"racklore/internal/store"
	"racklore/internal/transfer"
	"racklore/internal/update"
	"racklore/internal/view"
	"racklore/web"
)

// version setzt der Build über -ldflags.
var version = "dev"

const usage = `Aufruf: racklore <Befehl>

  serve                         Server starten (Standard)
  migrate                       nur das Datenbankschema aktualisieren
  backup  [--out DATEI|-]       Sicherung schreiben, auch im laufenden Betrieb
  restore --in DATEI|- [--force] Sicherung einspielen, nur bei gestopptem Server
  healthcheck                   Zustand des laufenden Servers prüfen
  openapi                       Schnittstellenbeschreibung ausgeben
  version                       Version ausgeben
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	command := "serve"
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	switch command {
	case "version":
		fmt.Println(version)
		return nil
	case "openapi":
		return printOpenAPI()
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	}

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	// Protokoll nach stderr, damit "backup --out -" ein sauberes Archiv nach stdout schreibt.
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))

	switch command {
	case "serve":
		return serve(ctx, cfg, log)
	case "migrate":
		return migrate(ctx, cfg, log)
	case "backup":
		return runBackup(ctx, cfg, args)
	case "restore":
		return runRestore(ctx, cfg, log, args)
	case "healthcheck":
		return healthcheck(ctx, cfg)
	}
	fmt.Fprint(os.Stderr, usage)
	return fmt.Errorf("unbekannter befehl %q", command)
}

func serve(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	started := time.Now()
	release, err := openDataDir(cfg)
	if err != nil {
		return err
	}
	defer release()
	db, err := openDB(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(ctx, log); err != nil {
		return err
	}
	types := entrytype.NewService(db)
	if err := types.SyncBuiltins(ctx); err != nil {
		return fmt.Errorf("eingebaute typen abgleichen: %w", err)
	}
	nodes := node.NewService(db)
	nodes.ReviewDays = cfg.ReviewDays
	if count, err := nodes.SyncIndex(ctx); err != nil {
		return fmt.Errorf("suchindex aufbauen: %w", err)
	} else if count > 0 {
		log.Info("suchindex aufgebaut", "objekte", count)
	}
	box, err := secret.Load(cfg.SecretKey, cfg.DataDir)
	if err != nil {
		return err
	}
	authService, err := auth.NewService(ctx, db, box, cfg.SessionTTL)
	if err != nil {
		return err
	}
	authService.UseExternal(externalLogins(cfg.External, log))
	blobs, err := openBlobs(ctx, cfg)
	if err != nil {
		return err
	}
	files, err := file.NewService(db, blobs, cfg.DataDir, cfg.MaxUpload)
	if err != nil {
		return err
	}
	app, err := web.Files()
	if err != nil {
		return err
	}
	rights := access.NewService(db)
	auditLog, shares := audit.NewService(db), share.NewService(db, rights)
	guard, relations := outbound.NewGuard(cfg.OutboundAllow), relation.NewService(db)
	hooks := notify.NewService(db, box, guard, cfg.BaseURL, log)
	checks := monitor.NewService(db, guard, log)
	// Eigener Kontext, damit auch ein Startfehler die Sicherung beendet, bevor die Datenbank schließt.
	backupCtx, stopBackups := context.WithCancel(ctx)
	backups := backup.NewAuto(backupCtx, backup.AutoConfig{DataDir: cfg.DataDir, Dir: cfg.BackupDir, Every: cfg.BackupEvery, Keep: cfg.BackupKeep},
		db, blobs, log, func(ctx context.Context, code string) error { return hooks.Announce(ctx, notify.BackupFailed, code) })
	defer func() {
		stopBackups()
		backups.Wait()
	}()
	scanCtx, stopScans := context.WithCancel(ctx)
	finder := discovery.NewService(scanCtx, db, nodes, relations, types, box, guard,
		hooks.Announce, log)
	defer func() {
		stopScans()
		finder.Wait()
	}()
	updates := update.NewService(db, guard, version, log)
	moves, err := transfer.NewService(ctx, nodes, files, types, rights, relations, guard, cfg.DataDir, log)
	if err != nil {
		return err
	}
	handler, err := httpapi.New(httpapi.Deps{Config: cfg, Version: version, Log: log, Auth: authService,
		Access: rights, Nodes: nodes, Types: types,
		Library: library.NewService(db), Search: search.NewService(db), Files: files,
		Relations: relations, Cables: cable.NewService(db), Inventory: inventory.NewService(db), Views: view.NewService(db),
		Social: social.NewService(db), Audit: auditLog, Webhooks: hooks, Shares: shares, Transfer: moves, Monitor: checks, Backups: backups, Discovery: finder,
		Onboarding: onboarding.NewService(db, cfg.OutboundAllow, finder, hooks, backups),
		Updates:    updates,
		App:        app, Labels: web.Labels, Ready: db.Ping})
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	log.Info("racklore gestartet", "version", version, "adresse", listener.Addr().String(), "ms", time.Since(started).Milliseconds())
	if token := authService.SetupToken(); token != "" {
		log.Warn("ersteinrichtung offen: im browser öffnen und dieses einmalige token eingeben", "setup_token", token)
	}
	go hooks.Run(ctx, webhookInterval)
	go checks.Run(ctx, checkInterval)
	backups.Go(backupInterval)
	finder.Go(checkInterval)
	go repeat(ctx, log, time.Hour, map[string]func(context.Context) error{
		"abgelaufene sitzungen löschen":     authService.DeleteExpired,
		"abgelaufene freigabelinks löschen": shares.Clean,
		"alte meldungen löschen":            hooks.Clean,
		"verlauf der checks kürzen":         checks.Clean,
		"nach updates suchen":               updates.Daily,
		"audit-log kürzen": func(ctx context.Context) error {
			if cfg.AuditDays == 0 {
				return nil
			}
			return auditLog.DeleteBefore(ctx, time.Now().AddDate(0, 0, -cfg.AuditDays))
		},
		"papierkorb leeren": func(ctx context.Context) error { return emptyTrash(ctx, cfg.TrashDays, nodes, files, log) },
	})

	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(listener) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	log.Info("racklore wird beendet")
	shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

func externalLogins(c config.External, log *slog.Logger) auth.External {
	e := auth.External{GroupRoles: c.GroupRoles, DefaultRole: c.DefaultRole, AllowSignup: c.AllowSignup, Log: log}
	if c.OIDC != nil {
		e.OIDC = auth.NewOIDC(*c.OIDC)
	}
	if c.LDAP != nil {
		e.LDAP = auth.NewLDAP(*c.LDAP)
	}
	if c.SAML != nil {
		e.SAML = auth.NewSAML(*c.SAML)
	}
	return e
}

const (
	webhookInterval = 5 * time.Second
	checkInterval   = 5 * time.Second // wie oft nach fälligen Checks gesehen wird
	backupInterval  = time.Minute     // wie oft nach einer fälligen Sicherung gesehen wird
)

// repeat führt die Aufgaben sofort und danach regelmäßig aus. Eine gescheiterte hält die anderen nicht auf.
func repeat(ctx context.Context, log *slog.Logger, every time.Duration, jobs map[string]func(context.Context) error) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		for name, job := range jobs {
			if err := job(ctx); err != nil && ctx.Err() == nil {
				log.Warn(name, "fehler", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// emptyTrash löscht Abgelaufenes endgültig und gibt danach den Platz frei, auch für von Hand Gelöschtes.
func emptyTrash(ctx context.Context, days int, nodes *node.Service, files *file.Service, log *slog.Logger) error {
	if days > 0 {
		before := time.Now().AddDate(0, 0, -days)
		n, err := nodes.PurgeBefore(ctx, before)
		if err != nil {
			return err
		}
		f, err := files.PurgeBefore(ctx, before)
		if err != nil {
			return err
		}
		if n+f > 0 {
			log.Info("papierkorb geleert", "baum", n, "dateien", f)
		}
	}
	count, err := files.Sweep(ctx)
	if count > 0 {
		log.Info("unbenutzte dateiinhalte gelöscht", "anzahl", count)
	}
	return err
}

func openBlobs(ctx context.Context, cfg config.Config) (blob.Store, error) {
	if cfg.S3 == nil {
		return blob.NewLocal(cfg.DataDir), nil
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return blob.NewS3(ctx, *cfg.S3)
}

// openDataDir prüft den Datenordner früh, weil falsche Rechte bei Bind-Mounts der häufigste Startfehler sind.
func openDataDir(cfg config.Config) (release func(), err error) {
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return nil, fmt.Errorf("datenordner %s: %w", cfg.DataDir, err)
	}
	release, err = backup.Lock(cfg.DataDir)
	if errors.Is(err, os.ErrPermission) {
		return nil, fmt.Errorf("kein Schreibrecht auf %s. Der Container läuft als Benutzer %d; bei einem Bind-Mount hilft: chown -R %d:%d <Ordner>",
			cfg.DataDir, os.Getuid(), os.Getuid(), os.Getgid())
	}
	return release, err
}

func openDB(ctx context.Context, cfg config.Config) (*store.DB, error) {
	if cfg.DatabaseURL != "" {
		return store.OpenPostgres(ctx, cfg.DatabaseURL, cfg.DataDir)
	}
	return store.Open(ctx, cfg.DataDir)
}

func migrate(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	release, err := openDataDir(cfg)
	if err != nil {
		return err
	}
	defer release()
	db, err := openDB(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	return db.Migrate(ctx, log)
}

func runBackup(ctx context.Context, cfg config.Config, args []string) (err error) {
	flags := flag.NewFlagSet("backup", flag.ContinueOnError)
	out := flags.String("out", "-", "Zieldatei oder - für die Standardausgabe")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if _, err := os.Stat(cfg.DataDir + "/" + store.DBFile); err != nil && cfg.DatabaseURL == "" {
		return fmt.Errorf("keine datenbank gefunden: %w", err)
	}
	db, err := openDB(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	blobs, err := openBlobs(ctx, cfg)
	if err != nil {
		return err
	}
	create := func(w io.Writer) error {
		missing, err := backup.Create(ctx, db, blobs, cfg.DataDir, w)
		for _, sum := range missing {
			fmt.Fprintln(os.Stderr, "Warnung: Dateiinhalt fehlt im Speicher und damit in der Sicherung:", sum)
		}
		if cfg.SecretKey == nil && err == nil {
			fmt.Fprintln(os.Stderr, "Hinweis: Der Schlüssel "+cfg.DataDir+"/secret.key ist nicht enthalten. Bewahre ihn getrennt auf, siehe README.")
		}
		return err
	}
	if *out == "-" {
		return create(os.Stdout)
	}
	f, err := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(*out) // unvollständige Sicherungen nicht liegen lassen
		}
	}()
	if err := errors.Join(create(f), f.Sync(), f.Close()); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Sicherung geschrieben:", *out)
	return nil
}

func runRestore(ctx context.Context, cfg config.Config, log *slog.Logger, args []string) error {
	flags := flag.NewFlagSet("restore", flag.ContinueOnError)
	in := flags.String("in", "", "Sicherungsdatei oder - für die Standardeingabe")
	force := flags.Bool("force", false, "bestehende Datenbank umbenennen und ersetzen")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *in == "" {
		return errors.New("--in fehlt")
	}
	var source io.Reader = os.Stdin
	if *in != "-" {
		f, err := os.Open(*in)
		if err != nil {
			return err
		}
		defer f.Close()
		source = f
	}
	blobs, err := openBlobs(ctx, cfg)
	if err != nil {
		return err
	}
	var pg *store.DB
	if cfg.DatabaseURL != "" {
		if pg, err = openDB(ctx, cfg); err != nil {
			return err
		}
		defer pg.Close()
		// Legt das Schema an, falls es fehlt, und scheitert, solange ein Server diese Datenbank benutzt.
		if err := pg.Migrate(ctx, log); err != nil {
			return err
		}
		if err := pg.Claim(ctx); err != nil {
			return err
		}
	}
	previous, err := backup.Restore(ctx, cfg.DataDir, blobs, pg, source, *force)
	if previous != "" {
		fmt.Fprintln(os.Stderr, "Bisherige Daten aufbewahrt als:", previous)
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Sicherung eingespielt.")
	return nil
}

func healthcheck(ctx context.Context, cfg config.Config) error {
	_, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+"/readyz", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return nil
}

func printOpenAPI() error {
	files, err := web.Files()
	if err != nil {
		return err
	}
	s, err := httpapi.New(httpapi.Deps{Version: "1", Log: slog.New(slog.DiscardHandler), App: files})
	if err != nil {
		return err
	}
	data, err := s.OpenAPI()
	if err != nil {
		return err
	}
	_, err = fmt.Println(string(data))
	return err
}
