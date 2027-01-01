package config

import (
	"strings"
	"testing"
	"time"
)

func load(env map[string]string) (Config, error) {
	return Load(func(k string) string { return env[k] })
}

func TestDefaults(t *testing.T) {
	c, err := load(nil)
	if err != nil || c.Addr != ":8080" || c.DataDir != "/data" || len(c.TrustedProxies) != 0 {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestReportsAllErrors(t *testing.T) {
	_, err := load(map[string]string{"RACKLORE_BASE_URL": "wiki.lan/unterpfad", "RACKLORE_TRUSTED_PROXIES": "traefik",
		"RACKLORE_SESSION_TTL": "1s", "RACKLORE_LOG_LEVEL": "laut", "RACKLORE_ADDR": "8080"})
	if err == nil {
		t.Fatal("Fehler erwartet")
	}
	for _, key := range []string{"BASE_URL", "TRUSTED_PROXIES", "SESSION_TTL", "LOG_LEVEL", "ADDR"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("%s fehlt in: %v", key, err)
		}
	}
}

func TestProxies(t *testing.T) {
	c, err := load(map[string]string{"RACKLORE_TRUSTED_PROXIES": "10.0.0.5, 172.16.0.0/12"})
	if err != nil || len(c.TrustedProxies) != 2 || c.TrustedProxies[0].Bits() != 32 {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestUploadLimitAndS3(t *testing.T) {
	load := func(env map[string]string) (Config, error) {
		return Load(func(k string) string { return env[k] })
	}
	c, err := load(map[string]string{"RACKLORE_MAX_UPLOAD": "2 gb"})
	if err != nil || c.MaxUpload != 2e9 || c.S3 != nil {
		t.Fatalf("%+v %v", c, err)
	}
	for _, bad := range []string{"0MB", "-1MB", "viel", "12", "99999999GB"} {
		if _, err := load(map[string]string{"RACKLORE_MAX_UPLOAD": bad}); err == nil {
			t.Errorf("%q angenommen", bad)
		}
	}
	s3 := map[string]string{"RACKLORE_S3_ENDPOINT": "https://s3.lan:9000", "RACKLORE_S3_BUCKET": "b", "RACKLORE_S3_ACCESS_KEY": "a"}
	if _, err := load(s3); err == nil {
		t.Error("unvollständige S3-Angaben angenommen")
	}
	s3["RACKLORE_S3_SECRET_KEY"] = "s"
	if c, err := load(s3); err != nil || c.S3 == nil || c.S3.Region != "us-east-1" {
		t.Errorf("%+v %v", c.S3, err)
	}
}

func TestBackup(t *testing.T) {
	c, err := load(map[string]string{"RACKLORE_DATA_DIR": "/daten"})
	if err != nil || c.BackupEvery != 24*time.Hour || c.BackupKeep != 7 || c.BackupDir != "/daten/backups" {
		t.Fatalf("%+v %v", c, err)
	}
	c, err = load(map[string]string{"RACKLORE_BACKUP_EVERY": "0", "RACKLORE_BACKUP_DIR": "/nas"})
	if err != nil || c.BackupEvery != 0 || c.BackupDir != "/nas" {
		t.Fatalf("%+v %v", c, err)
	}
	for key, bad := range map[string]string{"RACKLORE_BACKUP_EVERY": "5m", "RACKLORE_BACKUP_KEEP": "0", "RACKLORE_BACKUP_DIR": "nas"} {
		if _, err := load(map[string]string{key: bad}); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s=%s: %v", key, bad, err)
		}
	}
}
