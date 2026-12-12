import argparse
import json
import re
import subprocess
import time
import uuid
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import Request, urlopen

parser = argparse.ArgumentParser(description="Verify Nalakarsa on the local Docker Compose stack.")
parser.add_argument("--faults", action="store_true", help="Restart Identity and Timeline to verify isolation and event retry")
options = parser.parse_args()
workspace = Path(__file__).resolve().parents[1]
compose = ["docker", "compose", "--env-file", ".env.microservices.local"]

def compose_call(*args, **kwargs):
    return subprocess.run(compose + list(args), cwd=workspace, check=True, text=True, **kwargs)

def local_url(service, port):
    address = compose_call("port", service, port, capture_output=True).stdout.strip()
    if not re.fullmatch(r"127\.0\.0\.1:\d+", address):
        raise RuntimeError(f"{service} needs a loopback binding for this test")
    return "http://" + address

api = local_url("gateway", "8080")
mail = local_url("mailpit", "8025")
run_id = uuid.uuid4().hex[:10]
password = "LocalReview!173"

def request(label, method, path, expected, body=None, token=None, base=api, report=True):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    data = json.dumps(body).encode() if body is not None else None
    incoming = Request(base + path, method=method, data=data, headers=headers)
    try:
        with urlopen(incoming, timeout=5) as response:
            status = response.status
            raw = response.read()
    except HTTPError as error:
        status = error.code
        raw = error.read()
    try:
        payload = json.loads(raw) if raw else {}
    except json.JSONDecodeError:
        payload = {}
    expected_statuses = expected if isinstance(expected, tuple) else (expected,)
    if status not in expected_statuses:
        message = (payload.get('error') or {}).get('message') or payload.get('message', '')
        raise AssertionError(f"{label}: HTTP {status}, expected {expected}, {message}")
    if report:
        print(f"PASS {label} ({status})", flush=True)
    return payload

def email_body(email, subject_fragment):
    for _ in range(25):
        data = request("Mailpit inbox", "GET", "/api/v1/messages", 200, base=mail, report=False)
        for message in data["messages"]:
            address_matches = any(x.get("Address") == email for x in message["To"])
            if address_matches and subject_fragment.lower() in message["Subject"].lower():
                details = request("Mailpit message", "GET", "/api/v1/message/" + message["ID"], 200, base=mail, report=False)
                return details["HTML"]
        time.sleep(0.4)
    raise AssertionError("Expected test email was not delivered")

def signup(name):
    email = f"{name.lower()}.{run_id}@example.test"
    register = {
        "email": email, "password": password, "security_question": "favorite_animal",
        "security_answer": "otter", "role": "akademisi", "expertise": "Data Engineering",
        "firstName": name, "lastName": "Review", "fullName": name + " Review",
        "affiliation": "Fixture Lab", "location": "Jakarta",
    }
    account = request(name + " register", "POST", "/api/v1/auth/register", 201, register)["data"]["user"]
    login = {"email": email, "password": password}
    code = re.search(r">(\d{6})</span>", email_body(email, "verifikasi"))
    assert code, "Verification message has no code"
    request(name + " verify email", "POST", "/api/v1/auth/verify-email", 200, {"email": email, "code": code[1]})
    session = request(name + " login", "POST", "/api/v1/auth/login", 200, login)["data"]
    return str(uuid.UUID(account["id"])), email, session["access_token"], session["refresh_token"]

request("gateway liveness", "GET", "/healthz", (200, 204))
request("internal API not exposed by gateway", "POST", "/internal/v1/events", 404, {})
request("protected endpoint requires a token", "GET", "/api/v1/users/me", 401)

owner, owner_email, auth, refresh = signup("Amina")
partner, _, partner_auth, _ = signup("Bima")
request("profile edit", "PATCH", "/api/v1/users/me", 200, {"bio": "Local check"}, auth)
profile = request("profile read", "GET", "/api/v1/users/me", 200, token=auth)["data"]
assert profile["bio"] == "Local check"
session = request("refresh token", "POST", "/api/v1/auth/refresh", 200, {"refresh_token": refresh})["data"]
auth = session["access_token"]
connection = request("connection request", "POST", "/api/v1/connections/requests", 201, {"target_user_id": partner}, auth)["data"]["id"]
request("connection accept", "PATCH", f"/api/v1/connections/requests/{connection}/accept", 200, token=partner_auth)
request("partner alias", "GET", "/api/v1/users/me/partners", 200, token=auth)
request("user suggestions alias", "GET", "/api/v1/users/suggestions", 200, token=auth)

discussion = request("create public discussion", "POST", "/api/v1/discussions", 201,
    {"title": "Public discussion " + run_id, "description": "Smoke test", "category": "Technology", "visibility": "open"}, auth)["data"]["id"]
request("discussion detail", "GET", f"/api/v1/discussions/{discussion}", 200)
request("reply to discussion", "POST", f"/api/v1/discussions/{discussion}/replies", 201, {"content": "Interested in this work"}, partner_auth)
voted = request("discussion vote", "POST", f"/api/v1/discussions/{discussion}/votes", 200, token=partner_auth)
assert voted["data"]["has_upvoted"]
request("discussion unvote", "DELETE", f"/api/v1/discussions/{discussion}/votes", 200, token=partner_auth)
collab = request("collaboration request", "POST", f"/api/v1/discussions/{discussion}/collaboration-requests", 201,
    {"proposed_contribution": "I can prepare the dataset."}, partner_auth)["data"]["id"]
approved = request("approve collaboration", "PATCH", f"/api/v1/collaborations/requests/{collab}/approve", 200, {}, auth)["data"]
project, group = approved["projectId"], approved["groupChatId"]
members = request("read project members", "GET", f"/api/v1/projects/{project}/members", 200)["data"]
assert partner in json.dumps(members)
request("my projects alias", "GET", "/api/v1/users/me/projects", 200, token=auth)
request("profile stats across services", "GET", f"/api/v1/users/{owner}/stats", 200)

msg_text = "Baseline message " + run_id
request("send group message", "POST", f"/api/v1/chats/groups/{group}/messages", 201, {"text": msg_text}, partner_auth)
messages = request("read group messages", "GET", f"/api/v1/chats/groups/{group}/messages", 200, token=auth)["data"]
assert msg_text in json.dumps(messages)
notifications = request("read collaboration notification", "GET", "/api/v1/notifications", 200, token=partner_auth)["data"]
assert project in json.dumps(notifications)
request("dashboard", "GET", "/api/v1/dashboard", 200, token=auth)
request("follow publication author", "POST", f"/api/v1/users/{owner}/follow", 200, token=partner_auth)
sql = f"""INSERT INTO publications (owner_id, publication_type, title, summary, content, category, status)
VALUES ('{owner}', 'ARTICLE', 'Fixture publication A', 'A', 'A', 'Technology', 'PUBLISHED'),
       ('{owner}', 'ARTICLE', 'Fixture publication B', 'B', 'B', 'Technology', 'PUBLISHED');"""

def database_sql(service, statement):
    command = (
        'case "$1" in community) export PGPASSWORD="$COMMUNITY_DB_PASSWORD" ;; '
        'timeline) export PGPASSWORD="$TIMELINE_DB_PASSWORD" ;; *) exit 1 ;; esac; '
        'exec psql -h 127.0.0.1 -U "${1}_app" -d "nalakarsa_${1}" -At -v ON_ERROR_STOP=1'
    )
    result = compose_call("exec", "-T", "db", "sh", "-ec", command, "sh", service,
                          input=statement, capture_output=True)
    return result.stdout.strip()

database_sql("timeline", sql)
access = database_sql("timeline", """
    SELECT has_database_privilege(current_user, 'nalakarsa_identity', 'CONNECT') OR
           has_database_privilege(current_user, 'nalakarsa_community', 'CONNECT') OR
           has_schema_privilege(current_user, 'public', 'CREATE') OR
           EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_name = 'users' AND column_name IN ('password_hash', 'email'));
""")
assert access == "f", "Timeline role must not access other databases, own DDL or hold identity credentials"
print("PASS Timeline database privilege and public projection boundaries", flush=True)

def wait_for(label, fn, seconds=20):
    deadline = time.monotonic() + seconds
    while True:
        result = fn()
        if result:
            print("PASS " + label, flush=True)
            return result
        if time.monotonic() >= deadline:
            raise AssertionError(label + " did not reach the expected state")
        time.sleep(0.35)

def following_publications():
    payload = request("publication feed while projecting follows", "GET", "/api/v1/publications/feed?scope=following&limit=1", 200,
        token=partner_auth, report=False)
    return payload["data"]

wait_for("follow event observed in Timeline", following_publications)
first = request("publication feed following", "GET", "/api/v1/publications/feed?scope=following&limit=1", 200, token=partner_auth)
assert len(first["data"]) == 1 and first["meta"]["has_more"]
publication = first["data"][0]["id"]
cursor = first["meta"]["next_cursor"]
second = request("publication feed next cursor", "GET", "/api/v1/publications/feed?scope=following&limit=1&cursor=" + cursor, 200, token=partner_auth)
assert len(second["data"]) == 1 and second["data"][0]["id"] != publication and not second["meta"]["has_more"]
save_url = f"/api/v1/publications/{publication}/save"
for expected_count in (1, 1):
    saved = request("publication save idempotency", "POST", save_url, 200, token=partner_auth)["data"]
    assert saved["is_saved"] and saved["save_count"] == expected_count
unsaved = request("publication unsave", "DELETE", save_url, 200, token=partner_auth)["data"]
assert not unsaved["is_saved"] and unsaved["save_count"] == 0
def feed_contains(kind, item_id):
    feed = request("aggregated following feed", "GET", "/api/v1/feed?scope=following&limit=50", 200, token=partner_auth, report=False)
    return any(row["kind"] == kind and row["id"] == item_id for row in feed["data"])

wait_for("aggregated feed displays publication", lambda: feed_contains("publication", publication))
wait_for("aggregated feed displays discussion", lambda: feed_contains("discussion", discussion))
wait_for("aggregated feed displays active collaboration", lambda: feed_contains("project", project))
request("make discussion private", "PATCH", f"/api/v1/discussions/{discussion}", 200, {"visibility": "private"}, auth)
request("public access to private discussion denied", "GET", f"/api/v1/discussions/{discussion}", (403, 404))
assert not feed_contains("discussion", discussion), "Private discussion must be hidden as soon as access changes"
print("PASS private discussion excluded from aggregated feed", flush=True)

if options.faults:
    compose_call("stop", "timeline", stdout=subprocess.DEVNULL)
    try:
        request("Timeline unavailable", "GET", "/api/v1/feed", (502, 503, 504), token=partner_auth)
        request("profile available with Timeline stopped", "GET", "/api/v1/users/me", 200, token=auth)
        pending = request("discussion write with Timeline stopped", "POST", "/api/v1/discussions", 201,
            {"title": "Outbox retry " + run_id, "description": "Smoke check", "category": "Technology", "visibility": "open"}, auth)["data"]["id"]
        pending = str(uuid.UUID(pending))
        pending_where = f"destination = 'timeline' AND aggregate_key = '{pending}' AND kind = 'discussion.changed.v1'"
        wait_for("failed delivery retained in Community outbox", lambda: database_sql("community",
            f"SELECT count(*) FROM service_outbox WHERE {pending_where} AND delivered_at IS NULL AND attempts > 0") == "1")
    finally:
        compose_call("up", "-d", "--no-deps", "--wait", "timeline", stdout=subprocess.DEVNULL)
    wait_for("pending event delivered after Timeline recovered", lambda: feed_contains("discussion", pending))
    database_sql("community",
        f"UPDATE service_outbox SET delivered_at = NULL, next_attempt_at = now() WHERE {pending_where}")
    wait_for("duplicate event acknowledged", lambda: database_sql("community",
        f"SELECT count(*) FROM service_outbox WHERE {pending_where} AND delivered_at IS NOT NULL") == "1")
    assert database_sql("timeline", f"SELECT count(*) FROM community_feed_items WHERE id = '{pending}'") == "1"
    print("PASS replay kept a single feed projection", flush=True)

    compose_call("stop", "identity", stdout=subprocess.DEVNULL)
    try:
        request("Identity unavailable", "GET", "/api/v1/users/me", (502, 503, 504), token=auth)
        request("existing access token works in Community", "GET", "/api/v1/dashboard", 200, token=auth)
        request("existing access token works in Timeline", "GET", "/api/v1/publications/feed", 200, token=auth)
    finally:
        compose_call("up", "-d", "--no-deps", "--wait", "identity", stdout=subprocess.DEVNULL)

request("logout", "POST", "/api/v1/auth/logout", 200, {"refresh_token": session["refresh_token"]}, auth)
request("homepage hero", "GET", "/api/v1/homepage/hero", 200)
request("topics catalog", "GET", "/api/v1/topics", 200)
standalone = request("create standalone project", "POST", "/api/v1/projects", 201,
    {"title": "Baseline application flow", "description": "Project smoke check", "category": "Technology"}, auth)["data"]["id"]
request("open standalone project", "PATCH", f"/api/v1/projects/{standalone}", 200, {"status": "open"}, auth)
application = request("submit project application", "POST", f"/api/v1/projects/{standalone}/applications", 201,
    {"message":"I would like to contribute."}, partner_auth)["data"]["id"]
request("accept project application", "PATCH", f"/api/v1/projects/{standalone}/applications/{application}", 200,
    {"status": "accepted"}, auth)
milestone = request("create milestone", "POST", f"/api/v1/projects/{standalone}/milestones", 201,
    {"title":"Prepare dataset", "assignee_id":partner}, auth)["data"]["id"]
request("complete milestone", "PATCH", f"/api/v1/projects/{standalone}/milestones/{milestone}", 200,
    {"title":"Prepare dataset", "status":"completed", "assignee_id":partner}, auth)
direct = request("start direct conversation", "POST", "/api/v1/conversations/direct", 200,
    {"target_user_id": partner}, auth)["data"]["id"]
request("send direct message", "POST", f"/api/v1/conversations/{direct}/messages", 201,
    {"text":"Baseline direct " + run_id}, auth)
direct_messages = request("read direct messages", "GET", f"/api/v1/conversations/{direct}/messages", 200, token=partner_auth)
assert "Baseline direct " + run_id in json.dumps(direct_messages)
request("password reset request", "POST", "/api/v1/auth/forgot-password", 200,
    {"email":owner_email, "security_question":"favorite_animal", "security_answer":"otter"})
reset_link = re.search(r"/reset-password\?token=([A-Za-z0-9._-]+)", email_body(owner_email, "password"))
assert reset_link, "Password reset email has no reset link"
new_password = "AnotherLocal!183"
request("password reset", "POST", "/api/v1/auth/reset-password", 200, {"token":reset_link[1], "new_password":new_password})
request("login with new password", "POST", "/api/v1/auth/login", 200, {"email":owner_email, "password":new_password})
print("Nalakarsa E2E completed.", flush=True)
