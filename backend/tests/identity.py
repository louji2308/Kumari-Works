"""Identity management journeys on the disposable database supplied by tests/run.py."""

import base64
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timedelta, timezone
import hashlib
import hmac
import json
import os
from pathlib import Path
import secrets
import shutil
import struct
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid


def now():
    return datetime.now(timezone.utc)


def expires_at(body):
    return datetime.fromisoformat(body["expiresAt"].replace("Z", "+00:00"))


def step():
    return int(time.time()) // 30


def code(setup_key, counter):
    secret = base64.b32decode(setup_key + "=" * (-len(setup_key) % 8))
    digest = hmac.digest(secret, struct.pack(">Q", counter), "sha1")
    offset = digest[-1] & 15
    value = struct.unpack_from(">I", digest, offset)[0] & 0x7fffffff
    return f"{value % 1000000:06d}"


def previous_code(setup_key):
    # Avoid reaching the server after the previous slot falls out of its acceptance window.
    remaining = 30 - time.time() % 30
    if remaining < 2:
        time.sleep(remaining + 0.1)
    return code(setup_key, step() - 1)


def wrong_code(setup_key):
    current = step()
    nearby = {code(setup_key, current + shift) for shift in range(-1, 3)}
    return next(f"{value:06d}" for value in range(5) if f"{value:06d}" not in nearby)


def parallel(call, *args):
    ready = threading.Barrier(len(args))

    def run(arg):
        ready.wait(timeout=10)
        return call(arg)

    with ThreadPoolExecutor(max_workers=len(args)) as pool:
        return list(pool.map(run, args))


class IdentityJourney:
    def __init__(self, exe):
        self.exe = exe
        self.base = os.environ["KW_URL"] + "/api/v1/"
        self.seeded = json.loads(Path(os.environ["KW_KEYS"]).read_text())["pd"]
        self.psql = shutil.which("psql")
        self.private_values = []
        self.admin_token = None

    def sql(self, statement):
        parsed = urllib.parse.urlsplit(os.environ["DATABASE_URL"])
        params = urllib.parse.parse_qs(parsed.query)
        env = dict(os.environ)
        if parsed.hostname:
            env["PGHOST"] = parsed.hostname
        if parsed.port:
            env["PGPORT"] = str(parsed.port)
        if parsed.username:
            env["PGUSER"] = urllib.parse.unquote(parsed.username)
        if parsed.password:
            env["PGPASSWORD"] = urllib.parse.unquote(parsed.password)
        if parsed.path.lstrip("/"):
            env["PGDATABASE"] = urllib.parse.unquote(parsed.path.lstrip("/"))
        if params.get("sslmode"):
            env["PGSSLMODE"] = params["sslmode"][0]
        result = subprocess.run(
            [self.psql, "-XqAt", "-v", "ON_ERROR_STOP=1", "-c", statement],
            env=env,
            capture_output=True, text=True, timeout=20,
        )
        assert result.returncode == 0, "Identity test database command failed"
        return result.stdout.strip()

    def request(self, method, path, expected, *, token=None, body=None, version=None, key=None):
        headers = {}
        data = None
        if token:
            headers["Authorization"] = "Bearer " + token
        if version is not None:
            headers["If-Match"] = f'"{version}"'
        if body is not None:
            headers["Content-Type"] = "application/json"
            headers["Idempotency-Key"] = key or str(uuid.uuid4())
            data = json.dumps(body).encode()
        request = urllib.request.Request(self.base + path, data, headers, method=method)
        try:
            with urllib.request.urlopen(request, timeout=20) as response:
                status, raw, media = response.status, response.read(), response.headers.get("Content-Type", "")
        except urllib.error.HTTPError as error:
            with error:
                status, raw, media = error.code, error.read(), error.headers.get("Content-Type", "")
        if expected is not None:
            allowed = (expected,) if isinstance(expected, int) else expected
            assert status in allowed, f"{method} {path} returned {status}, expected {allowed}"
        return status, json.loads(raw) if raw and "json" in media else {}

    def get(self, path, expected=200, *, token=None):
        return self.request("GET", path, expected, token=token)[1]

    def post(self, path, body, expected=200, **kwargs):
        return self.request("POST", path, expected, body=body, **kwargs)[1]

    def manage(self, path, body, expected=200, **kwargs):
        return self.post("identity/officers" + path, body, expected, token=self.admin_token, **kwargs)

    def remember(self, value):
        assert isinstance(value, str) and len(value) >= 16, "Expected private value"
        self.private_values.append(value)
        return value

    def invitation(self, body):
        assert expires_at(body) > now(), "Invitation must have a future expiration"
        return self.remember(body["invitation"])

    def bootstrap(self, username):
        return subprocess.run(
            [self.exe, "bootstrap-admin", username], capture_output=True, timeout=20,
        )

    def login(self, username, password, otp, expected=200):
        return self.post("auth/login", dict(username=username, password=password, code=otp), expected)

    def session(self, username, password, otp):
        response = self.login(username, password, otp)
        assert abs(expires_at(response) - now() - timedelta(hours=8)) < timedelta(minutes=2)
        return self.remember(response["token"])

    def start(self, invitation, username):
        setup = self.post("auth/enrollment/start", dict(invitation=invitation))
        assert setup["username"] == username
        assert expires_at(setup) > now()
        qr = base64.b64decode(setup["qrPng"], validate=True)
        assert qr.startswith(b"\x89PNG\r\n\x1a\n"), "Expected PNG authenticator QR code"
        return self.remember(setup["setupKey"])

    def complete(self, invitation, password, otp, expected=200):
        return self.post("auth/enrollment/complete", dict(invitation=invitation, password=password, code=otp), expected)

    def create_admin(self):
        usernames = ("identity-admin-a", "identity-admin-b")
        results = parallel(self.bootstrap, *usernames)
        assert sum(result.returncode == 0 for result in results) == 1, "Bootstrap must have one winner"
        winner = next(i for i, result in enumerate(results) if result.returncode == 0)
        username = usernames[winner]
        invite = self.invitation(json.loads(results[winner].stdout))
        assert self.bootstrap("identity-admin-late").returncode != 0, "Bootstrap cannot be repeated"

        rejected = (400, 401, 404, 409, 410, 422)
        password = self.remember(secrets.token_urlsafe(24))
        self.complete(invite, password, "123456", rejected)
        self.post("auth/enrollment/start", dict(invitation=secrets.token_urlsafe(32)), rejected)
        self.login(username, password, "123456", 401)
        setup_key = self.start(invite, username)
        self.complete(invite, "short", code(setup_key, step()), rejected)
        self.complete(invite, password, wrong_code(setup_key), rejected)

        # Confirm using the previous valid slot, leaving the current slot free for sign-in.
        confirmation = previous_code(setup_key)

        def attempt(_):
            status, response = self.request(
                "POST", "auth/enrollment/complete", None,
                body=dict(invitation=invite, password=password, code=confirmation),
            )
            assert status in (200, *rejected), f"Concurrent activation returned {status}"
            return status, response.get("activated")

        attempts = parallel(attempt, 1, 2)
        assert attempts.count((200, True)) == 1
        assert sum(status == 200 for status, _ in attempts) == 1
        self.post("auth/enrollment/start", dict(invitation=invite), rejected)
        self.complete(invite, password, confirmation, rejected)
        self.login(username, password, confirmation, 401)
        assert self.bootstrap(username).returncode != 0, "Bootstrap cannot reset an active administrator"
        self.admin_token = self.session(username, password, code(setup_key, step()))
        me = self.get("me", token=self.admin_token)
        assert set(me["permissions"]) == {"self", "identity_admin"}
        self.admin_id = str(uuid.UUID(me["officerId"]))
        print("PASS one-time bootstrap, confirmed enrollment and replay protection")

    def provision(self):
        admin_only = ("identity/options", "identity/officers")
        self.post("auth/register", {}, 404)
        for path in admin_only:
            self.get(path, 401)
            self.get(path, 403, token=self.seeded)
        self.get("payments", 403, token=self.admin_token)
        self.post(
            f"claims/{uuid.uuid4()}/approve",
            dict(taskId=str(uuid.uuid4()), evidenceIds=[str(uuid.uuid4())], reason="Verify permission separation"),
            403, token=self.admin_token, version=1,
        )

        options = self.get("identity/options", token=self.admin_token)
        assert "ae" in {role["code"] for role in options["roles"]}
        assert {"identity_admin", "identity-admin"}.isdisjoint(role["code"] for role in options["roles"])
        assert all(role["name"] for role in options["roles"])
        assert all(block["name"] for block in options["blocks"])
        assert "LIB" in options["schemes"]

        works = self.get("works?limit=100", token=self.seeded)["items"]
        library = next(work for work in works if work["scheme"] == "LIB")
        self.block = library["blockId"]
        assert any(work["blockId"] == self.block and work["scheme"] != "LIB" for work in works)
        assert any(work["blockId"] != self.block and work["scheme"] == "LIB" for work in works)
        assert self.block in {block["id"] for block in options["blocks"]}
        self.works = works
        self.username = "identity-officer"
        self.grants = dict(role="ae", district=False, blockIds=[self.block], schemes=["LIB"])
        application = dict(self.grants, username=self.username, displayName="Identity Test Officer")
        invalid = (400, 409, 422)
        for changes in (
            dict(username="spaces are invalid"),
            dict(role="identity_admin"),
            dict(role="identity-admin"),
            dict(blockIds=[str(uuid.uuid4())]),
            dict(schemes=["NOT-A-REGISTER-SCHEME"]),
            dict(blockIds=[], schemes=[]),
            dict(limitPaise=-1),
            dict(permissions=["identity_admin"]),
        ):
            self.manage("", dict(application, **changes), invalid)
        self.post("identity/officers", application, 403, token=self.seeded)
        create_key = str(uuid.uuid4())
        provisioned = self.manage("", application, 201, key=create_key)
        assert self.manage("", application, 201, key=create_key) == provisioned
        assert all(provisioned[k] == v for k, v in application.items())
        assert provisioned["status"] == "pending"
        self.officer_id = str(uuid.UUID(provisioned["id"]))
        self.path = "/" + self.officer_id
        self.manage("", application, (409, 422))
        self.login(self.username, secrets.token_urlsafe(24), "123456", 401)
        self.manage(self.path + "/access", dict(self.grants, reason="Require a version"), 428)
        self.manage(self.path + "/access", dict(self.grants, role="identity-admin", reason="Forbidden role"),
                    invalid, version=provisioned["version"])
        page = self.get("identity/officers?limit=100", token=self.admin_token)
        assert provisioned in page["items"]
        print("PASS dedicated identity permission and validated provisioning")

    def account(self):
        page = self.get("identity/officers?limit=100", token=self.admin_token)
        return next(row for row in page["items"] if row["id"] == self.officer_id)

    def issue(self, kind, reason):
        return self.invitation(self.manage(
            self.path + "/invite", dict(kind=kind, reason=reason), (200, 201),
            version=self.account()["version"],
        ))

    def expect_scope(self, token, predicate):
        page = self.get("works?limit=100", token=token)
        visible = {work["id"] for work in self.works if predicate(work)}
        assert 0 < len(visible) < len(self.works), "Fixture must exercise included and excluded scopes"
        assert visible == {work["id"] for work in page["items"]}
        hidden = next(work["id"] for work in self.works if work["id"] not in visible)
        self.get(f"works/{hidden}", 404, token=token)

    def exercise_account(self):
        rejected = (400, 401, 404, 409, 410, 422)
        expired = self.issue("enrollment", "Issue invitation for expiry check")
        old_setup = self.start(expired, self.username)
        if self.psql:
            self.sql(
                "UPDATE kw.enrollment_invitations SET expires_at = now()-interval '1 second' "
                f"WHERE officer_id = '{self.officer_id}' AND used_at IS NULL"
            )
            self.post("auth/enrollment/start", dict(invitation=expired), rejected)
            self.complete(expired, secrets.token_urlsafe(24), code(old_setup, step()), rejected)

        blocked = self.issue("enrollment", "Verify enrollment attempt limits")
        blocked_setup = self.start(blocked, self.username)
        for _ in range(6):
            self.complete(blocked, secrets.token_urlsafe(24), wrong_code(blocked_setup), 401)
        self.post("auth/enrollment/start", dict(invitation=blocked), 401)
        self.complete(blocked, secrets.token_urlsafe(24), code(blocked_setup, step()), 401)

        invite = self.issue("enrollment", "Confirm scoped field appointment")
        self.post("auth/enrollment/start", dict(invitation=expired), rejected)
        setup = self.start(invite, self.username)
        first_password = self.remember(secrets.token_urlsafe(24))
        assert self.complete(invite, first_password, previous_code(setup))["activated"] is True
        assert self.account()["status"] == "active"
        first_token = self.session(self.username, first_password, code(setup, step()))
        self.expect_scope(first_token, lambda w: w["blockId"] == self.block and w["scheme"] == "LIB")
        self.get("identity/officers", 403, token=first_token)

        paused = self.manage(
            self.path + "/status", dict(action="suspend", reason="Suspend after duty review"),
            version=self.account()["version"],
        )
        assert paused["status"] == "suspended"
        self.get("me", 401, token=first_token)
        self.login(self.username, first_password, code(setup, step() + 1), 401)
        restored = self.manage(
            self.path + "/status", dict(action="restore", reason="Reinstate duty with fresh enrollment"),
            version=paused["version"],
        )
        assert restored["status"] == "pending"
        self.login(self.username, first_password, code(setup, step() + 1), 401)
        self.post("auth/enrollment/start", dict(invitation=invite), rejected)
        restored_invite = self.issue("enrollment", "Set up restored account")
        restored_setup = self.start(restored_invite, self.username)
        restored_password = self.remember(secrets.token_urlsafe(24))
        assert self.complete(restored_invite, restored_password, previous_code(restored_setup))["activated"]
        restored_token = self.session(self.username, restored_password, code(restored_setup, step()))

        recovery = self.issue("recovery", "Replace lost authenticator")
        assert self.account()["status"] == "pending"
        self.get("me", 401, token=restored_token)
        self.login(self.username, restored_password, code(restored_setup, step() + 1), 401)
        recovered_setup = self.start(recovery, self.username)
        assert recovered_setup != restored_setup, "Recovery must issue a fresh authenticator"
        recovered_password = self.remember(secrets.token_urlsafe(24))
        assert self.complete(recovery, recovered_password, previous_code(recovered_setup))["activated"]
        self.login(self.username, restored_password, code(recovered_setup, step()), 401)
        old_otp = code(restored_setup, step())
        if old_otp not in {code(recovered_setup, step() + shift) for shift in range(-1, 3)}:
            self.login(self.username, recovered_password, old_otp, 401)
        otp = code(recovered_setup, step())

        def signin(_):
            return self.request("POST", "auth/login", (200, 401),
                                body=dict(username=self.username, password=recovered_password, code=otp))

        results = parallel(signin, 1, 2)
        assert sorted(status for status, _ in results) == [200, 401]
        recovered_token = self.remember(next(result["token"] for status, result in results if status == 200))
        print("PASS two simultaneous sign-ins cannot both consume the same authenticator code")
        self.expect_scope(
            recovered_token, lambda work: work["blockId"] == self.block and work["scheme"] == "LIB",
        )

        # Replace the block-and-scheme duty with a scheme-only duty and confirm both access paths.
        version = self.account()["version"]
        new_grants = dict(self.grants, blockIds=[])
        change = dict(new_grants, reason="Transfer to district-wide library inspections")
        self.manage(self.path + "/access", change, (409, 412), version=version - 1)
        updated = self.manage(self.path + "/access", change, version=version)
        assert updated["version"] > version and updated["blockIds"] == []
        self.get("me", 401, token=recovered_token)
        new_token = self.session(self.username, recovered_password, code(recovered_setup, step() + 1))
        self.expect_scope(new_token, lambda work: work["scheme"] == "LIB")

        print("PASS scope replacement, suspension, restoration and credential recovery")
        self.exercise_inactivity(new_token)

    def exercise_inactivity(self, token):
        if self.psql:
            token_hash = hashlib.sha256(token.encode()).hexdigest()
            self.sql(
                "UPDATE kw.identities SET last_seen_at = now()-interval '19 minutes' "
                f"WHERE token_hash = '{token_hash}'"
            )
            self.get("me", token=token)
            assert self.sql(
                "SELECT last_seen_at > now()-interval '1 minute' FROM kw.identities "
                f"WHERE token_hash = '{token_hash}'"
            ) == "t", "An authenticated request must refresh the idle timer"
            self.sql(
                "UPDATE kw.identities SET last_seen_at = now()-interval '20 minutes 10 seconds' "
                f"WHERE token_hash = '{token_hash}'"
            )
            self.get("me", 401, token=token)
            self.sql(
                "UPDATE kw.identities SET last_seen_at = now(), expires_at = now()-interval '1 second' "
                f"WHERE token_hash = '{token_hash}'"
            )
            self.get("me", 401, token=token)
            print("PASS active request renews the idle timer, and both session limits are enforced")

    def exercise_rate_limit(self):
        if not self.psql:
            return
        bucket = hashlib.sha256(b"127.0.0.1|/auth/login").hexdigest()
        # Leave time for the database and HTTP round trip in the same rate window.
        remaining = 300 - time.time() % 300
        if remaining < 5:
            time.sleep(remaining + 0.1)
        self.sql(
            "UPDATE kw.authentication_rate SET hits=90, "
            "window_start=date_bin(interval '5 minutes',clock_timestamp(),timestamptz '2000-01-01') "
            f"WHERE bucket='{bucket}'"
        )
        result = self.login("unknown-limit", secrets.token_urlsafe(24), "000000", 429)
        assert result["code"] == "AUTH_RATE_LIMIT"
        print("PASS login burst limit is enforced outside the sign-in transaction")

    def inspect_storage(self):
        if not self.psql:
            print("SKIP database expiry, idle-timeout and secret storage assertions (psql unavailable)")
            return
        entity_ids = f"('{self.admin_id}', '{self.officer_id}')"
        events = self.sql(
            f"SELECT action, body::text FROM kw.audit WHERE entity_id IN {entity_ids} ORDER BY at_time"
        )
        actions = {line.split("|", 1)[0] for line in events.splitlines()}
        expected = {
            "AdminBootstrap", "OfficerProvisioned", "OfficerAccessChanged", "OfficerSuspended",
            "OfficerRestored", "OfficerEnrollmentIssued", "OfficerRecoveryAuthorized", "OfficerEnrolled",
        }
        assert expected <= actions, f"Missing audit actions: {sorted(expected - actions)}"
        assert "Replace lost authenticator" in events, "Audit must retain the recovery reason"
        database_surfaces = events + self.sql(
            "SELECT row_to_json(invitation) FROM kw.enrollment_invitations invitation "
            f"WHERE officer_id IN {entity_ids}; "
            "SELECT row_to_json(credential) FROM kw.credentials credential "
            f"WHERE officer_id IN {entity_ids}; "
            "SELECT response::text FROM kw.idempotency WHERE response IS NOT NULL"
        )
        assert all(value not in database_surfaces for value in self.private_values), "Private credential stored in plaintext"
        print("PASS account lifecycle is audited without persisting plaintext secrets")


def main():
    if (
        os.environ.get("KW_MODE") != "test"
        or not os.environ.get("KW_TEST_DATABASE_URL")
        or os.environ.get("DATABASE_URL") != os.environ["KW_TEST_DATABASE_URL"]
    ):
        raise SystemExit("Run identity tests through tests/run.py on a fresh disposable database.")
    journey = IdentityJourney(sys.argv[1])
    journey.create_admin()
    journey.provision()
    journey.exercise_account()
    journey.inspect_storage()
    journey.exercise_rate_limit()


if __name__ == "__main__":
    main()
