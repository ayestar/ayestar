"""Shared verbatim by the npm CLI and both independently distributed plugins."""
import fcntl
import json
import os
import sys
import tempfile
import time
from contextlib import contextmanager
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import urlencode
from urllib.request import HTTPRedirectHandler, Request, build_opener

# AYESTAR_CONFIG_DIR gives one machine separate logins, e.g. per Claude profile.
DIRECTORY = Path(os.environ.get("AYESTAR_CONFIG_DIR") or Path(os.environ.get("XDG_CONFIG_HOME") or Path.home() / ".config") / "ayestar")
# Legacy hooks equate the existence of credentials.json with upload consent.
LEGACY = DIRECTORY / "credentials.json"
CREDENTIALS = DIRECTORY / "agent-login.json"


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None  # Never forward a bearer or refresh token to another URL.


open_request = build_opener(NoRedirect).open


def read(path):
    try:
        return json.loads(path.read_text())
    except FileNotFoundError:
        return {}


def write(path, value):
    path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    fd, name = tempfile.mkstemp(dir=path.parent)
    try:
        with os.fdopen(fd, "w") as out:
            json.dump(value, out)
        os.replace(name, path)
    finally:
        Path(name).unlink(missing_ok=True)


@contextmanager
def locked():
    # WorkOS rotates refresh tokens. Login, logout and capture settings must
    # serialize with refresh or a late response can restore an old account.
    DIRECTORY.mkdir(parents=True, exist_ok=True, mode=0o700)
    fd = os.open(LEGACY.with_suffix(".lock"), os.O_CREAT | os.O_RDWR, 0o600)
    with os.fdopen(fd) as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        yield


def saved(base):
    login = read(CREDENTIALS)
    return login if login.get("server") == base else {}


def current(base):
    """Caller holds locked()."""
    login = saved(base)
    if not login.get("refresh_token"):
        raise ValueError("Run npx ayestar login")
    if login.get("expires_at", 0) > time.time() + 60:
        return login
    body = urlencode({
        "grant_type": "refresh_token",
        "refresh_token": login["refresh_token"],
        "client_id": login["client_id"],
    }).encode()
    try:
        with open_request(Request(login["token_endpoint"], body), timeout=5) as response:
            token = json.load(response)
    except HTTPError as error:
        if error.code == 400 and json.load(error).get("error") == "invalid_grant":
            write(CREDENTIALS, {"server": base})
            raise ValueError("Login expired. Run npx ayestar login") from error
        raise
    login.update(
        access_token=token["access_token"],
        refresh_token=token.get("refresh_token", login["refresh_token"]),
        expires_at=int(time.time()) + int(token["expires_in"]),
    )
    write(CREDENTIALS, login)
    return login


def command(action, base):
    with locked():
        if action == "login":
            write(CREDENTIALS, json.load(sys.stdin))
            LEGACY.unlink(missing_ok=True)
        elif action == "logout":
            login = read(CREDENTIALS) or read(LEGACY)
            LEGACY.unlink(missing_ok=True)
            CREDENTIALS.unlink(missing_ok=True)
            return login
        elif action == "token":
            return current(base)["access_token"]
        elif action in ("on", "off"):
            login = saved(base)
            if not login.get("refresh_token"):
                raise ValueError("Run npx ayestar login")
            login["capture"] = action == "on"
            write(CREDENTIALS, login)
        else:
            raise ValueError("Unknown login command")


if __name__ == "__main__":
    try:
        print(json.dumps(command(*sys.argv[1:])))
    except (ValueError, OSError, KeyError) as error:
        sys.exit(str(error))
