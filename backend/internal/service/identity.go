package service

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"net"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	qrcode "github.com/skip2/go-qrcode"
)

const (
	identityAdminRole  = "identity-admin"
	invitationMinutes  = 30
	invitationAttempts = 6
	sessionHours       = 8
	idleMinutes        = 20
)

var managedRoles = map[string]string{
	"acc": "Accounts", "ae": "Assistant Engineer", "aee": "Assistant Executive Engineer",
	"bdo": "Block Development Officer", "col": "District supervision", "data": "Register operator",
	"os": "Overseer", "pd": "Project Director", "prep": "Bill preparer", "qc": "Quality reviewer",
	"review": "Scrutiny officer", "vp": "Referral officer",
}

const accountSQL = `select jsonb_strip_nulls(jsonb_build_object(
	'id',o.id,'version',c.version,'username',c.username,'displayName',o.display_name,
	'role',a.role_code,'status',c.state,'district',coalesce(a.scope->'district','false'::jsonb),
	'blockIds',coalesce(a.scope->'blockIds','[]'::jsonb),'schemes',coalesce(a.scope->'schemes','[]'::jsonb),
	'limitPaise',a.limit_paise))
	from officer_accounts c join officers o on o.id=c.officer_id
	join assignments a on a.officer_id=o.id and a.order_ref='IDENTITY' and a.revoked_at is null
	where kw.is_identity_admin() and not o.synthetic and a.role_code<>'identity-admin'`

func (q *req) identityAdmin() {
	q.must("identity_admin")
	if q.str("select kw.is_identity_admin()::text") != "true" {
		fail(403, "DENIED", "Identity administration permission required")
	}
}

func (q *req) readIdentity() any {
	q.identityAdmin()
	switch q.path {
	case "/identity/options":
		codes := make([]string, 0, len(managedRoles))
		for code := range managedRoles {
			codes = append(codes, code)
		}
		sort.Strings(codes)
		roles := make([]M, 0, len(codes))
		for _, code := range codes {
			roles = append(roles, M{"code": code, "name": managedRoles[code]})
		}
		var schemes []string
		check(q.scan("select coalesce(array_agg(distinct scheme order by scheme),'{}') from works").Scan(&schemes))
		return M{
			"roles":   roles,
			"blocks":  q.all("select jsonb_build_object('id',id,'name',code) from blocks order by code"),
			"schemes": schemes,
		}
	case "/identity/officers":
		return q.pg(q.all(accountSQL + " order by c.username"))
	}
	panic("unknown identity read")
}

func (q *req) accessRules() (string, M, any) {
	role := get(q.body, "role")
	input(managedRoles[role] != "", "Select an approved officer role")
	blockIDs, schemes := list(q.body["blockIds"]), list(q.body["schemes"])
	district := q.body["district"] == true
	input(district == (len(blockIDs)+len(schemes) == 0), "Choose district-wide access or restrict the officer by block or scheme")
	scope := M{}
	if district {
		scope["district"] = true
	}
	if len(blockIDs) > 0 {
		input(q.str("select count(*)::text from blocks where id::text = any($1::text[])", scopeValues(blockIDs)) == strconv.Itoa(len(blockIDs)), "Choose distinct existing blocks")
		scope["blockIds"] = blockIDs
	}
	if len(schemes) > 0 {
		input(q.str("select count(distinct scheme)::text from works where scheme = any($1::text[])", scopeValues(schemes)) == strconv.Itoa(len(schemes)), "Choose distinct existing schemes")
		scope["schemes"] = schemes
	}
	var limit any
	if q.body["limitPaise"] != nil {
		limit = num(q.body["limitPaise"])
	}
	return role, scope, limit
}

func scopeValues(values []any) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, value.(string))
	}
	return result
}

func (q *req) account(id string) M {
	return q.one(accountSQL+" and o.id=$1", id)
}

func (q *req) lockOfficer(id string) {
	q.str("select id::text from officers where id=$1 for update", id)
}

func (q *req) revokeSessions(id string) {
	q.exec("delete from identities where assignment_id in (select id from assignments where officer_id=$1)", id)
	q.exec("delete from devices where officer_id=$1", id)
}

func (q *req) retireInvitations(id string) {
	q.exec("update enrollment_invitations set used_at=clock_timestamp(),secret_sealed=null where officer_id=$1 and used_at is null", id)
}

func (q *req) accountState(id, state string) {
	q.exec("update officer_accounts set state=$2,version=version+1 where officer_id=$1", id, state)
	q.exec("update officers set active=$2 where id=$1", id, state == "active")
}

func (q *req) newAccount(username, display, role string, scope M, limit any) string {
	input(usernamePattern.MatchString(username), "Enter a valid username")
	input(display != "", "Enter the officer's display name")
	require(q.str("select (not exists(select from credentials where username=$1))::text", username) == "true", "Username is already in use")
	id := q.str("insert into officers(subject,display_name,active) values($1,$2,false) returning id::text", "managed-"+uid(), display)
	q.exec("insert into officer_accounts(officer_id,username,state) values($1,$2,'pending')", id, username)
	q.exec("insert into assignments(officer_id,role_code,valid_during,order_ref,scope,limit_paise) values($1,$2,tstzrange(now(),null),'IDENTITY',$3,$4)", id, role, scope, limit)
	return id
}

func (q *req) writeIdentity() any {
	q.identityAdmin()
	if q.path == "/identity/officers" {
		role, scope, limit := q.accessRules()
		id := q.newAccount(get(q.body, "username"), get(q.body, "displayName"), role, scope, limit)
		q.audit("", "", id, "OfficerProvisioned", M{"role": role, "scope": scope, "limitPaise": limit})
		return q.account(id)
	}
	id := q.id
	// Check that this actor can manage the target before taking any lock on it.
	q.account(id)
	q.lockOfficer(id)
	account := q.account(id)
	q.lock(account)
	reason := get(q.body, "reason")
	switch q.path {
	case "/identity/officers/{officerId}/access":
		role, scope, limit := q.accessRules()
		q.exec("update assignments set role_code=$2,scope=$3,limit_paise=$4,version=version+1 where officer_id=$1 and order_ref='IDENTITY' and revoked_at is null", id, role, scope, limit)
		q.exec("update officer_accounts set version=version+1 where officer_id=$1", id)
		q.revokeSessions(id)
		q.audit("", "", id, "OfficerAccessChanged", M{"reason": reason, "previousRole": account["role"], "role": role, "scope": scope, "limitPaise": limit})
	case "/identity/officers/{officerId}/status":
		if q.body["action"] == "suspend" {
			require(account["status"] != "suspended", "Account is already suspended")
			q.accountState(id, "suspended")
			q.retireInvitations(id)
			q.revokeSessions(id)
			q.exec("delete from credentials where officer_id=$1", id)
			q.audit("", "", id, "OfficerSuspended", M{"reason": reason})
		} else {
			require(account["status"] == "suspended", "Only suspended accounts can be restored")
			q.accountState(id, "pending")
			q.audit("", "", id, "OfficerRestored", M{"reason": reason})
		}
	case "/identity/officers/{officerId}/invite":
		if q.body["kind"] == "recovery" {
			require(account["status"] == "active", "Only active accounts can start recovery")
			q.accountState(id, "pending")
			q.revokeSessions(id)
			q.exec("delete from credentials where officer_id=$1", id)
			q.audit("", "", id, "OfficerRecoveryAuthorized", M{"reason": reason})
		} else {
			require(account["status"] == "pending", "Only pending accounts can receive an enrollment invitation")
			q.exec("update officer_accounts set version=version+1 where officer_id=$1", id)
			q.audit("", "", id, "OfficerEnrollmentIssued", M{"reason": reason})
		}
		return q.newInvitation(id)
	default:
		panic("unknown identity command")
	}
	return q.account(id)
}

func (q *req) newInvitation(id string) M {
	if len(q.Secret) != 32 {
		fail(503, "SIGN_IN_UNAVAILABLE", "Identity enrollment is not configured on this server")
	}
	q.retireInvitations(id)
	raw := make([]byte, 32)
	_, err := rand.Read(raw)
	check(err)
	code := base64.RawURLEncoding.EncodeToString(raw)
	var expires time.Time
	check(q.scan(`insert into enrollment_invitations(code_hash,officer_id,expires_at)
		values($1,$2,clock_timestamp()+make_interval(mins=>$3)) returning expires_at`,
		hash([]byte(code)), id, invitationMinutes).Scan(&expires))
	return M{"invitation": code, "expiresAt": expires.UTC().Format(time.RFC3339)}
}

// BootstrapAdmin is a local deployment operation. The API cannot create an identity
// administrator. An expired first invitation may be reissued until the account is activated.
func (a *App) BootstrapAdmin(ctx context.Context, username string) (M, error) {
	var invitation M
	err := a.atomic(ctx, func(q *req) {
		q.clock()
		q.user = "bootstrap"
		admins := q.all(`select jsonb_build_object('id',o.id,'username',c.username,'state',c.state)
			from officers o join assignments a on a.officer_id=o.id
			join officer_accounts c on c.officer_id=o.id where a.role_code='identity-admin'`)
		var id string
		if len(admins) == 0 {
			id = q.newAccount(username, "Identity administrator", identityAdminRole, M{}, nil)
		} else {
			admin := admins[0]
			require(admin["state"] == "pending" && admin["username"] == username, "Identity administrator already established")
			id = get(admin, "id")
			q.lockOfficer(id)
			require(q.str("select state from officer_accounts where officer_id=$1", id) == "pending", "Identity administrator already established")
			require(q.str(`select (not exists(select from enrollment_invitations where officer_id=$1 and used_at is null
				and expires_at>clock_timestamp()))::text`, id) == "true", "The first administrator invitation is still active")
		}
		invitation = q.newInvitation(id)
		q.audit("", "", id, "AdminBootstrap", M{"reason": "deployment bootstrap"})
	})
	return invitation, err
}

func invalidInvitation() {
	fail(401, "INVITATION", "This invitation is invalid, expired or already used")
}

func (q *req) enrollment() any {
	q.clock()
	if len(q.Secret) != 32 {
		fail(503, "SIGN_IN_UNAVAILABLE", "Identity enrollment is not configured on this server")
	}
	digest := hash([]byte(get(q.body, "invitation")))
	var id string
	// All lifecycle mutations for an officer take the same row lock. Re-read the
	// invitation after acquiring it so expiry, reissue and concurrent use are atomic.
	err := q.scan(`select o.id::text from officers o join enrollment_invitations i on i.officer_id=o.id
		where i.code_hash=$1 and not o.synthetic for update of o`, digest).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		invalidInvitation()
	}
	check(err)
	var username string
	var sealed []byte
	var expires time.Time
	var attempts int
	err = q.scan(`select a.username,i.secret_sealed,i.expires_at,i.failures from enrollment_invitations i
		join officer_accounts a on a.officer_id=i.officer_id
		where i.code_hash=$1 and i.officer_id=$2 and i.used_at is null and a.state='pending'
		and i.expires_at>clock_timestamp() and i.failures<$3`, digest, id, invitationAttempts).Scan(&username, &sealed, &expires, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		invalidInvitation()
	}
	check(err)
	if q.path == "/auth/enrollment/start" {
		var secret []byte
		if len(sealed) == 0 {
			secret = make([]byte, 20)
			_, err = rand.Read(secret)
			check(err)
			sealed, err = seal(q.Secret, id, secret)
			check(err)
			q.exec("update enrollment_invitations set secret_sealed=$2 where code_hash=$1", digest, sealed)
		} else {
			secret, err = unseal(q.Secret, id, sealed)
			check(err)
		}
		setupKey := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
		png, err := qrcode.Encode(authenticatorURI(username, setupKey), qrcode.Medium, 256)
		check(err)
		return M{"username": username, "setupKey": setupKey, "qrPng": base64.StdEncoding.EncodeToString(png),
			"expiresAt": expires.UTC().Format(time.RFC3339)}
	}
	if len(sealed) == 0 {
		fail(409, "SETUP_REQUIRED", "Open the authenticator setup before verifying a code")
	}
	secret, err := unseal(q.Secret, id, sealed)
	check(err)
	step, ok := matchStep(secret, time.Now(), -1, get(q.body, "code"))
	if !ok {
		if attempts+1 == invitationAttempts {
			q.retireInvitations(id)
		}
		q.exec("update enrollment_invitations set failures=$2 where code_hash=$1", digest, attempts+1)
		q.user = id
		q.audit("", "", id, "OfficerEnrollmentFailed", M{"reason": "verification"})
		check(q.tx.Commit(q.ctx))
		fail(401, "ENROLLMENT_CODE", "The authenticator code was not accepted")
	}
	password, err := hashPassword(get(q.body, "password"))
	check(err)
	// Code processing and password hashing may cross the invitation deadline.
	if q.exec(`update enrollment_invitations set used_at=clock_timestamp(),secret_sealed=null
		where code_hash=$1 and used_at is null and expires_at>clock_timestamp()`, digest) != 1 {
		invalidInvitation()
	}
	role := q.str("select role_code from assignments where officer_id=$1 and order_ref='IDENTITY' and revoked_at is null", id)
	q.exec(`insert into credentials(officer_id,username,password_hash,totp_sealed,permissions,last_step)
		values($1,$2,$3,$4,$5,$6)`, id, username, password, sealed, managedPermissions(role), step)
	q.accountState(id, "active")
	q.user = id
	q.audit("", "", id, "OfficerEnrolled", M{"reason": "authenticator verified"})
	return M{"activated": true}
}

func managedPermissions(role string) []string {
	if role == identityAdminRole {
		return []string{"identity_admin", "self"}
	}
	if managedRoles[role] == "" {
		return []string{}
	}
	perms := []string{"self", "read", "download", "evaluate"}
	for _, grant := range seedGrants[role] {
		if grant != "test" && grant != "delegate" {
			perms = append(perms, grant)
		}
	}
	return perms
}

// Limits apply before parsing or hashing and persist independently of the auth transaction.
func (a *App) authBudget(ctx context.Context, remote, operation string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	var hits int
	err = a.DB.QueryRow(ctx, `with snapshot as (
		select date_bin(interval '5 minutes',clock_timestamp(),timestamptz '2000-01-01') as started
	)
	insert into authentication_rate(bucket,window_start,hits)
	values($1,(select started from snapshot),1)
	on conflict(bucket) do update set window_start=excluded.window_start,
	 hits=case when authentication_rate.window_start=excluded.window_start then authentication_rate.hits+1 else 1 end
	where authentication_rate.window_start<excluded.window_start
		or (authentication_rate.window_start=excluded.window_start and authentication_rate.hits<$2)
	returning hits`, hash([]byte(host+"|"+operation)), 90).Scan(&hits)
	if errors.Is(err, pgx.ErrNoRows) {
		return false
	}
	check(err)
	return true
}
