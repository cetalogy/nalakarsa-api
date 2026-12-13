"""Uji melalui Gateway loopback dengan satu akun QA yang sudah diverifikasi."""
import argparse
import getpass
import json
import re
import time
import uuid
from urllib.error import HTTPError
from urllib.request import ProxyHandler, build_opener, Request

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--port", type=int, default=18080)
parser.add_argument("--register", action="store_true", help="Daftarkan akun QA baru dan verifikasi OTP sebelum uji login")
options = parser.parse_args()
base = f"http://127.0.0.1:{options.port}"
client = build_opener(ProxyHandler({}))


def call(method, path, expected, body=None, token=None):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    data = json.dumps(body).encode() if body is not None else None
    req = Request(base + path, data=data, headers=headers, method=method)
    try:
        response = client.open(req, timeout=8)
    except HTTPError as error:
        response = error
    with response:
        if response.code != expected:
            reason = f"{method} {path}: HTTP {response.code}, expected {expected}"
            try:
                error = json.load(response)["error"]
            except (ValueError, KeyError, TypeError):
                error = {}
            if isinstance(error, dict):
                msg = str(error.get("message", ""))
                if msg in {
                    "email is already registered", "email not verified", "invalid email or password",
                    "password must contain uppercase, lowercase, number, and special character",
                    "password must be at least 6 characters", "password must not exceed 72 characters",
                    "input contains prohibited words", "verification code is invalid or has expired",
                    "email or verification code is invalid", "verification code is invalid",
                }:
                    reason += f" — {msg}"
                state = re.search(r"SQLSTATE ([A-Z0-9]{5})\b", msg)
                if state:
                    reason += f" — SQLSTATE {state[1]}"
                if error.get("code") == "VALIDATION_ERROR" and isinstance(error.get("details"), dict):
                    reason += " — periksa field: " + ", ".join(error["details"])
                rid = error.get("request_id")
                if isinstance(rid, str) and re.fullmatch(r"[A-Za-z0-9_-]{1,128}", rid):
                    reason += f" (request_id={rid})"
            raise RuntimeError(reason)
        print(f"PASS {method} {path} ({response.code})", flush=True)
        if 200 <= expected < 300:
            return json.load(response)


def run():
    call("GET", "/healthz", 200)
    call("POST", "/internal/v1/events", 404, {})
    call("GET", "/api/v1/users/me", 401)
    email = input("Email akun QA baru: " if options.register else "Email akun QA terverifikasi: ").strip()
    login = {"email": email, "password": getpass.getpass("Password akun QA: ")}
    if options.register:
        call("POST", "/api/v1/auth/register", 201, {
            **login, "security_question": "favorite_animal",
            "security_answer": getpass.getpass("Jawaban keamanan hewan favorit: "),
            "role": "akademisi", "expertise": "Data Engineering",
            "firstName": "QA", "lastName": "Nest", "fullName": "QA Nest",
            "affiliation": "Nalakarsa", "location": "Jakarta",
        })
        code = getpass.getpass("Masukkan OTP 6 digit dari inbox QA: ").strip()
        call("POST", "/api/v1/auth/verify-email", 200, {"email": email, "code": code})
    session = call("POST", "/api/v1/auth/login", 200, login)["data"]
    token = session["access_token"]
    try:
        call("GET", "/api/v1/users/me", 200, token=token)
        call("GET", "/api/v1/dashboard", 200, token=token)
        created = call("POST", "/api/v1/discussions", 201, {
            "title": f"Nest QA {uuid.uuid4().hex[:12]}", "description": "Uji proyeksi feed",
            "category": "Technology", "visibility": "open",
        }, token)["data"]
        topic = str(uuid.UUID(created["id"]))
        try:
            call("GET", f"/api/v1/discussions/{topic}", 200)
            deadline = time.monotonic() + 30
            while time.monotonic() < deadline:
                page = call("GET", "/api/v1/feed?scope=for_you&limit=50", 200, token=token)
                if any(row["kind"] == "discussion" and row["id"] == topic for row in page["data"]):
                    print("PASS diskusi Community terlihat di feed Timeline")
                    break
                time.sleep(1)
            else:
                raise RuntimeError("Proyeksi diskusi belum terlihat dalam 30 detik")
        finally:
            call("DELETE", f"/api/v1/discussions/{topic}", 200, token=token)
    finally:
        call("POST", "/api/v1/auth/logout", 200, {"refresh_token": session["refresh_token"]}, token)


if __name__ == "__main__":
    try:
        run()
    except RuntimeError as error:
        raise SystemExit(str(error))
