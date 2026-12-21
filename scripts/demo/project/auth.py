import time

TOKEN_TTL = 1.0


def issue_token():
    return {"expires_at": time.time() + TOKEN_TTL}


def is_valid(token):
    return time.time() < token["expires_at"]
