"""Constant-time Bearer token validation for the Graphiti sidecar."""

import hmac
from typing import Optional


def validate_bearer_header(authorization: Optional[str], expected_key: str) -> bool:
    if not authorization or not expected_key:
        return False
    parts = authorization.strip().split(" ", 1)
    if len(parts) != 2 or parts[0].lower() != "bearer":
        return False
    token = parts[1].strip()
    if not token:
        return False
    return hmac.compare_digest(token, expected_key)
