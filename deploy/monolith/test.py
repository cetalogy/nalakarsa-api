"""Run only against the disposable containers started by test.sh."""
import json
import secrets
import subprocess
import sys
from urllib.error import HTTPError
from urllib.request import Request, urlopen

base, db = sys.argv[1:]
headers = {"Content-Type": "application/json"}


def call(method, path, status=200, payload=None):
    body = json.dumps(payload).encode() if payload is not None else None
    try:
        response = urlopen(Request(base + path, body, headers, method=method), timeout=10)
    except HTTPError as exc:
        response = exc
    with response:
        if response.status != status:
            raise RuntimeError(f"{method} {path} returned {response.status}, expected {status}")
        print("PASS", method, path, status)
        return json.loads(response.read() or b"{}").get("data")


call("GET", "/users/me", 401)
account = dict(email="test@example.invalid", password=secrets.token_hex(16) + "Aa1!")
call("POST", "/auth/register", 201, dict(
    **account, security_question="favorite_animal", security_answer="cat",
    role="profesional", firstName="CI", lastName="Test", fullName="CI Test",
    affiliation="Lab", location="Indonesia", expertise="Software", industry="IT"))
subprocess.run(["docker", "exec", db, "psql", "-U", "postgres", "-d", "nalakarsa",
                "-v", "ON_ERROR_STOP=1", "-c",
                "UPDATE users SET email_verified_at=now() WHERE email='test@example.invalid'"], check=True)
auth = call("POST", "/auth/login", payload=account)
headers["Authorization"] = "Bearer " + auth["access_token"]
call("GET", "/users/me")
call("GET", "/dashboard")
topic = call("POST", "/discussions", 201, dict(title="CI test", category="Opini", description="Discussion test"))
path = "/discussions/" + topic["id"]
call("GET", path)
assert any(row["id"] == topic["id"] for row in call("GET", "/discussions?scope=my_topics"))
call("DELETE", path)
call("POST", "/auth/logout", payload=dict(refresh_token=auth["refresh_token"]))
