package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"image/png"
	"net/netip"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"racklore/internal/problem"
)

const (
	totpPeriod     = 30
	recoveryCount  = 10
	recoveryLength = 16 // Zeichen Base32, also 80 Bit
	challengeTTL   = 5 * time.Minute
	maxChallenges  = 10_000
)

var (
	ErrChallenge = errors.New("anmeldung abgelaufen")
	ErrCode      = errors.New("code ungültig")
)

type TOTP struct {
	Secret    []byte // verschlüsselt
	Confirmed bool
}

type TOTPStore interface {
	// TOTP liefert problem.ErrNotFound, wenn nichts eingerichtet ist.
	TOTP(ctx context.Context, userID string) (TOTP, error)
	// SaveTOTP ersetzt eine unbestätigte Einrichtung und lässt eine bestätigte mit problem.ErrConflict unberührt.
	SaveTOTP(ctx context.Context, userID string, secret []byte, at time.Time) error
	// ConfirmTOTP schaltet die Einrichtung scharf, ersetzt die Wiederherstellungscodes
	// und beendet alle Sitzungen außer keep.
	ConfirmTOTP(ctx context.Context, userID string, step int64, recovery [][]byte, keep []byte) error
	// UseTOTPStep liefert false, wenn dieses oder ein späteres Zeitfenster schon benutzt wurde.
	UseTOTPStep(ctx context.Context, userID string, step int64) (bool, error)
	UseRecoveryCode(ctx context.Context, userID string, hash []byte) (bool, error)
	RecoveryCodesLeft(ctx context.Context, userID string) (int, error)
	DeleteTOTP(ctx context.Context, userID string) error
}

// challenge merkt sich zwischen Passwort und Code, wer sich gerade anmeldet.
// Der Zustand liegt im Speicher: Nach einem Neustart beginnt die Anmeldung von vorn.
type challenge struct {
	userID  string
	expires time.Time
}

func (s *Service) newChallenge(userID string) string {
	id, now := rand.Text(), s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, c := range s.challenges {
		if !now.Before(c.expires) || len(s.challenges) >= maxChallenges {
			delete(s.challenges, k)
		}
	}
	s.challenges[id] = challenge{userID, now.Add(challengeTTL)}
	return id
}

// CompleteMFA schließt eine Anmeldung mit Code oder Wiederherstellungscode ab.
func (s *Service) CompleteMFA(ctx context.Context, ip netip.Addr, id, code string) (Login, error) {
	s.mu.Lock()
	c, ok := s.challenges[id]
	s.mu.Unlock()
	if !ok || !s.now().Before(c.expires) {
		return Login{}, ErrChallenge
	}
	u, err := s.store.UserByID(ctx, c.userID)
	if errors.Is(err, problem.ErrNotFound) || err == nil && u.Disabled {
		return Login{}, ErrChallenge
	}
	if err != nil {
		return Login{}, err
	}
	if err := s.checkSecondFactor(ctx, u.ID, code); err != nil {
		if errors.Is(err, ErrCode) {
			if err := s.store.AuditAuth(ctx, u.ID, "login.failed", u.ID, map[string]any{"ip": ip.String(), "step": "mfa"}); err != nil {
				return Login{}, err
			}
		}
		return Login{}, err
	}
	s.mu.Lock()
	delete(s.challenges, id)
	s.mu.Unlock()
	return s.startSession(ctx, ip, u, "mfa")
}

func (s *Service) checkSecondFactor(ctx context.Context, userID, code string) error {
	key := "mfa|" + userID
	if err := s.throttle(key, limitPerUser); err != nil {
		return err
	}
	code = strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(code))
	var ok bool
	var err error
	if len(code) == recoveryLength {
		ok, err = s.store.UseRecoveryCode(ctx, userID, tokenHash(code))
	} else {
		ok, err = s.useTOTP(ctx, userID, code)
	}
	if err != nil {
		return err
	}
	if !ok {
		return ErrCode
	}
	s.limit.reset(key)
	return nil
}

func (s *Service) useTOTP(ctx context.Context, userID, code string) (bool, error) {
	t, err := s.store.TOTP(ctx, userID)
	if errors.Is(err, problem.ErrNotFound) || err == nil && !t.Confirmed {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	secret, err := s.box.Open("totp:"+userID, t.Secret)
	if err != nil {
		return false, err
	}
	step, ok, err := matchTOTP(string(secret), code, s.now())
	if err != nil || !ok {
		return false, err
	}
	return s.store.UseTOTPStep(ctx, userID, step)
}

// matchTOTP lässt ein Zeitfenster Abweichung zu und nennt das passende, damit es kein zweites Mal gilt.
func matchTOTP(secret, code string, now time.Time) (step int64, ok bool, err error) {
	current := now.Unix() / totpPeriod
	for _, s := range []int64{current, current - 1, current + 1} {
		want, err := totp.GenerateCodeCustom(secret, time.Unix(s*totpPeriod, 0),
			totp.ValidateOpts{Period: totpPeriod, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
		if err != nil {
			return 0, false, err
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return s, true, nil
		}
	}
	return 0, false, nil
}

type MFAStatus struct {
	Enabled  bool
	Recovery int // übrige Wiederherstellungscodes
}

func (s *Service) MFAStatus(ctx context.Context, u User) (MFAStatus, error) {
	t, err := s.store.TOTP(ctx, u.ID)
	if errors.Is(err, problem.ErrNotFound) || err == nil && !t.Confirmed {
		return MFAStatus{}, nil
	}
	if err != nil {
		return MFAStatus{}, err
	}
	left, err := s.store.RecoveryCodesLeft(ctx, u.ID)
	return MFAStatus{Enabled: true, Recovery: left}, err
}

type Enrollment struct {
	Secret string
	URL    string
	QR     string // data:-Adresse eines PNG
}

// BeginMFA verlangt das Passwort erneut, damit eine fremde offene Sitzung niemanden aussperren kann.
func (s *Service) BeginMFA(ctx context.Context, u User, password string) (Enrollment, error) {
	if err := s.confirmPassword(ctx, u, "password", password); err != nil {
		return Enrollment{}, err
	}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "Racklore", AccountName: u.Username, Period: totpPeriod})
	if err != nil {
		return Enrollment{}, err
	}
	img, err := key.Image(240, 240)
	if err != nil {
		return Enrollment{}, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return Enrollment{}, err
	}
	if err := s.store.SaveTOTP(ctx, u.ID, s.box.Seal("totp:"+u.ID, []byte(key.Secret())), s.now()); err != nil {
		return Enrollment{}, err
	}
	return Enrollment{Secret: key.Secret(), URL: key.URL(), QR: "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())}, nil
}

// ConfirmMFA schaltet MFA ein, sobald ein Code beweist, dass die App eingerichtet ist.
func (s *Service) ConfirmMFA(ctx context.Context, u User, session, code string) (recovery []string, err error) {
	key := "mfa|" + u.ID
	if err := s.throttle(key, limitPerUser); err != nil {
		return nil, err
	}
	t, err := s.store.TOTP(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	if t.Confirmed {
		return nil, problem.ErrConflict
	}
	secret, err := s.box.Open("totp:"+u.ID, t.Secret)
	if err != nil {
		return nil, err
	}
	step, ok, err := matchTOTP(string(secret), strings.ReplaceAll(code, " ", ""), s.now())
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, problem.Invalid("code", "wrong_code")
	}
	hashes := make([][]byte, recoveryCount)
	for i := range hashes {
		c := rand.Text()[:recoveryLength]
		hashes[i] = tokenHash(c)
		recovery = append(recovery, c[:4]+"-"+c[4:8]+"-"+c[8:12]+"-"+c[12:])
	}
	if err := s.store.ConfirmTOTP(ctx, u.ID, step, hashes, tokenHash(session)); err != nil {
		return nil, err
	}
	s.limit.reset(key)
	return recovery, s.store.AuditAuth(ctx, u.ID, "mfa.enable", u.ID, nil)
}

func (s *Service) DisableMFA(ctx context.Context, u User, code string) error {
	if err := s.checkSecondFactor(ctx, u.ID, code); err != nil {
		if errors.Is(err, ErrCode) {
			return problem.Invalid("code", "wrong_code")
		}
		return err
	}
	if err := s.store.DeleteTOTP(ctx, u.ID); err != nil {
		return err
	}
	return s.store.AuditAuth(ctx, u.ID, "mfa.disable", u.ID, nil)
}
