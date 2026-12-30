package service

// Sign-in: username, password (Argon2id) and a six-digit authenticator code (TOTP, RFC 6238).
// A successful sign-in issues an opaque bearer session. PostgreSQL stores only its hash.

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/argon2"
)

const (
	lockAttempts = 5  // consecutive failures before the account locks
	lockMinutes  = 15 // lock duration
	totpPeriod   = 30 // seconds per TOTP step
	minPassword  = 12
	argonTime    = 3
	argonMemory  = 64 * 1024 // KiB
	argonThreads = 2
)

var usernamePattern = regexp.MustCompile(`^[a-z0-9._-]{3,64}$`)

// hashPassword returns an encoded Argon2id hash with a random salt.
func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, 32)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// verifyPassword compares in constant time using the parameters stored with the hash.
func verifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var memory, iterations uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &threads); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// dummyHash lets unknown usernames pay the same hashing cost as real ones.
var dummyHash = sync.OnceValue(func() string {
	h, err := hashPassword("unused-placeholder-password")
	check(err)
	return h
})

// seal encrypts with AES-256-GCM. The officer ID is authenticated data, so a sealed secret cannot be moved between accounts.
func seal(key []byte, officer string, plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plain, []byte(officer)), nil
}

func unseal(key []byte, officer string, sealed []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	n := gcm.NonceSize()
	if len(sealed) < n {
		return nil, errors.New("sealed value too short")
	}
	return gcm.Open(nil, sealed[:n], sealed[n:], []byte(officer))
}

// totpCode is HOTP (RFC 4226) over the RFC 6238 time step, six digits, HMAC-SHA1.
func totpCode(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	o := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[o:o+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1000000)
}

// matchStep accepts the code for one step either side of now and only for steps after last,
// so a code that was accepted once cannot be accepted again.
func matchStep(secret []byte, now time.Time, last int64, code string) (int64, bool) {
	current := now.Unix() / totpPeriod
	found, ok := int64(0), false
	for s := current - 1; s <= current+1; s++ {
		if s <= last {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(totpCode(secret, s)), []byte(code)) == 1 {
			found, ok = s, true
		}
	}
	return found, ok
}

// grantsFor returns the permissions enrolment stores on the account. Each session copies them.
func grantsFor(subject string) ([]string, bool) {
	if subject == "ae-pipe" {
		return []string{"measure", "evidence", "upload", "act", "receive"}, true
	}
	g, ok := seedGrants[subject]
	return g, ok
}

func (q *req) login() M {
	q.clock()
	if len(q.Secret) != 32 {
		fail(503, "SIGN_IN_UNAVAILABLE", "Sign-in is not configured on this server")
	}
	username := strings.ToLower(strings.TrimSpace(get(q.body, "username")))
	password := get(q.body, "password")
	code := get(q.body, "code")
	var officer, hashed string
	var sealed []byte
	var perms []string
	var last int64
	var failures int
	var locked, synthetic bool
	err := q.scan(`select o.id::text from officers o join credentials c on c.officer_id=o.id
		where c.username=$1 and o.active and ($2='test' or not o.synthetic) for update of o`,
		username, q.Mode).Scan(&officer)
	if err == nil {
		err = q.scan(`select c.password_hash,c.totp_sealed,c.last_step,c.failures,
			coalesce(c.locked_until>clock_timestamp(),false),c.permissions,o.synthetic
			from credentials c join officers o on o.id=c.officer_id
			left join officer_accounts a on a.officer_id=o.id
			where c.officer_id=$1 and c.username=$2 and o.active
			and (o.synthetic and $3='test' or not o.synthetic and a.state='active')`,
			officer, username, q.Mode).Scan(&hashed, &sealed, &last, &failures, &locked, &perms, &synthetic)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		verifyPassword(dummyHash(), password)
		fail(401, "SIGN_IN", "Sign-in failed")
	}
	check(err)
	q.user = officer
	if locked {
		// Refuse before checking the password, so a locked account cannot be guessed against.
		fail(429, "LOCKED", fmt.Sprintf("Too many failed attempts. Wait %d minutes, then try again.", lockMinutes))
	}
	secret, err := unseal(q.Secret, officer, sealed)
	check(err)
	passOK := verifyPassword(hashed, password)
	step, codeOK := matchStep(secret, time.Now(), last, code)
	if !passOK || !codeOK {
		failures++
		if failures >= lockAttempts {
			q.exec("update credentials set failures=0,locked_until=clock_timestamp()+make_interval(mins => $2) where officer_id=$1", officer, lockMinutes)
		} else {
			q.exec("update credentials set failures=$2 where officer_id=$1", officer, failures)
		}
		q.audit("", "", officer, "postAuthLoginFailed", M{"reason": "credentials"})
		check(q.tx.Commit(q.ctx))
		fail(401, "SIGN_IN", "Sign-in failed")
	}
	q.exec("update credentials set failures=0,locked_until=null,last_step=$2,updated_at=now() where officer_id=$1", officer, step)
	var assignment, role string
	err = q.scan(`select id::text,role_code from assignments
		where officer_id=$1 and revoked_at is null and valid_during @> now()
		and ($2 or order_ref='IDENTITY')
		order by acting, lower(valid_during) desc limit 1`, officer, synthetic).Scan(&assignment, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		q.audit("", "", officer, "postAuthLoginFailed", M{"reason": "no assignment"})
		check(q.tx.Commit(q.ctx))
		fail(403, "NO_ASSIGNMENT", "No active assignment for this account")
	}
	check(err)
	if !synthetic {
		perms = managedPermissions(role)
	}
	raw := make([]byte, 32)
	_, err = rand.Read(raw)
	check(err)
	token := base64.RawURLEncoding.EncodeToString(raw)
	var expires time.Time
	check(q.scan(`insert into identities(token_hash,assignment_id,permissions,expires_at,seeded)
		values($1,$2,$3,clock_timestamp()+make_interval(hours => $4),false) returning expires_at`,
		hash([]byte(token)), assignment, perms, sessionHours).Scan(&expires))
	q.audit("", "", officer, "postAuthLogin", M{"reason": "session"})
	return M{"token": token, "expiresAt": expires.UTC().Format(time.RFC3339)}
}

// authenticatorURI is encoded into the locally generated setup QR.
func authenticatorURI(username, setupKey string) string {
	return "otpauth://totp/KumariWorks:" + username + "?secret=" + setupKey + "&issuer=KumariWorks&algorithm=SHA1&digits=6&period=30"
}

// Enroll sets up a development fixture and returns its private manual setup key.
func (a *App) Enroll(ctx context.Context, subject, username, password string) (string, error) {
	if a.Mode != "test" {
		return "", errors.New("CLI enrollment is available only in test mode")
	}
	if !usernamePattern.MatchString(username) {
		return "", errors.New("username must be 3-64 characters: a-z, 0-9, dot, underscore or hyphen")
	}
	if len(password) < minPassword || len(password) > 1024 {
		return "", fmt.Errorf("password must be %d-1024 characters", minPassword)
	}
	if len(a.Secret) != 32 {
		return "", errors.New("set KW_SECRET_KEY to 32 random bytes, base64 encoded")
	}
	grants, ok := grantsFor(subject)
	if !ok {
		return "", fmt.Errorf("no permission set for %q", subject)
	}
	perms := append(append([]string{}, grants...), "read", "self", "download", "evaluate")
	hashed, err := hashPassword(password)
	if err != nil {
		return "", err
	}
	secret := make([]byte, 20)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}
	var setupKey string
	err = a.atomic(ctx, func(q *req) {
		officer := q.str("select id::text from officers where subject=$1 and active and synthetic for update", subject)
		require(q.str("select (not exists(select from officer_accounts where username=$1))::text", username) == "true", "Username is already in use")
		sealed, e := seal(a.Secret, officer, secret)
		check(e)
		q.exec(`insert into credentials(officer_id,username,password_hash,totp_sealed,permissions) values($1,$2,$3,$4,$5)
			on conflict (officer_id) do update set username=excluded.username,password_hash=excluded.password_hash,
			totp_sealed=excluded.totp_sealed,permissions=excluded.permissions,last_step=-1,failures=0,locked_until=null,updated_at=now()`,
			officer, username, hashed, sealed, perms)
		setupKey = base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
		q.exec("delete from identities where not seeded and assignment_id in (select id from assignments where officer_id=$1)", officer)
	})
	return setupKey, err
}

// parseSecretKey reads KW_SECRET_KEY. It must decode to exactly 32 bytes.
func parseSecretKey(v string) ([]byte, error) {
	if v == "" {
		return nil, nil
	}
	k, err := base64.StdEncoding.DecodeString(v)
	if err != nil || len(k) != 32 {
		return nil, errors.New("KW_SECRET_KEY must be 32 random bytes, base64 encoded")
	}
	return k, nil
}
