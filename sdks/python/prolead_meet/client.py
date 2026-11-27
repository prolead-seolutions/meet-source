import hmac
import hashlib
import base64
import json
import time
from urllib.parse import urlencode, quote
from typing import Dict, Any, List, Optional
import urllib.request
import urllib.error

class ProLeadMeetClient:
    def __init__(
        self,
        secret: str,
        api_key: Optional[str] = None,
        project_id: Optional[str] = None,
        api_url: str = "http://localhost:8085/api/v1",
        client_url: str = "http://localhost:4201"
    ):
        self.secret = secret
        self.api_key = api_key
        self.project_id = project_id
        self.api_url = api_url.rstrip("/")
        self.client_url = client_url.rstrip("/")

    def _headers(self) -> Dict[str, str]:
        headers = {
            "Content-Type": "application/json",
            "Accept": "application/json",
            "User-Agent": "ProLead-Meet-Python-SDK/1.0"
        }
        if self.api_key:
            headers["X-ProLead-Key"] = self.api_key
            headers["X-API-Key"] = self.api_key
        return headers

    def create_room(self, title: str, custom_code: Optional[str] = None) -> Dict[str, Any]:
        data = {
            "project_id": self.project_id,
            "title": title
        }
        if custom_code:
            data["custom_code"] = custom_code

        req = urllib.request.Request(
            f"{self.api_url}/rooms",
            data=json.dumps(data).encode("utf-8"),
            headers=self._headers(),
            method="POST"
        )
        with urllib.request.urlopen(req) as resp:
            return json.loads(resp.read().decode("utf-8"))

    def get_room(self, room_code: str) -> Dict[str, Any]:
        req = urllib.request.Request(
            f"{self.api_url}/rooms/{quote(room_code)}",
            headers=self._headers(),
            method="GET"
        )
        with urllib.request.urlopen(req) as resp:
            return json.loads(resp.read().decode("utf-8"))

    def close_room(self, room_code: str) -> None:
        req = urllib.request.Request(
            f"{self.api_url}/rooms/{quote(room_code)}",
            headers=self._headers(),
            method="DELETE"
        )
        with urllib.request.urlopen(req) as resp:
            pass

    def generate_token(
        self,
        room_code: str,
        name: str,
        role: str = "speaker",
        recording_allowed: bool = False,
        ttl_seconds: int = 7200
    ) -> str:
        if not self.secret:
            raise ValueError("Secret is required to generate participant token")

        claims = {
            "project_id": self.project_id,
            "room_code": room_code.lower().strip(),
            "name": name,
            "role": role,
            "recording_allowed": recording_allowed,
            "exp": int(time.time()) + ttl_seconds
        }

        payload_bytes = json.dumps(claims, separators=(",", ":")).encode("utf-8")
        payload_b64 = base64.urlsafe_b64encode(payload_bytes).decode("utf-8").rstrip("=")

        mac = hmac.new(self.secret.encode("utf-8"), payload_b64.encode("utf-8"), hashlib.sha256)
        sig_b64 = base64.urlsafe_b64encode(mac.digest()).decode("utf-8").rstrip("=")

        return f"plt_{payload_b64}.{sig_b64}"

    def build_room_url(
        self,
        room_code: str,
        token: Optional[str] = None,
        extra_params: Optional[Dict[str, str]] = None
    ) -> str:
        base = f"{self.client_url}/room/{room_code}"
        params = {}
        if token:
            params["token"] = token
        if extra_params:
            params.update(extra_params)
        if params:
            return f"{base}?{urlencode(params)}"
        return base

    def get_room_metrics(self, room_code: str) -> Dict[str, Any]:
        req = urllib.request.Request(
            f"{self.api_url}/rooms/{quote(room_code)}/metrics",
            headers=self._headers(),
            method="GET"
        )
        with urllib.request.urlopen(req) as resp:
            return json.loads(resp.read().decode("utf-8"))

    def generate_ai_summary(
        self,
        room_code: str,
        transcripts: List[str],
        chat_messages: List[str]
    ) -> Dict[str, Any]:
        data = {
            "room_code": room_code,
            "transcripts": transcripts,
            "chat_messages": chat_messages
        }
        req = urllib.request.Request(
            f"{self.api_url}/meetings/summary",
            data=json.dumps(data).encode("utf-8"),
            headers=self._headers(),
            method="POST"
        )
        with urllib.request.urlopen(req) as resp:
            return json.loads(resp.read().decode("utf-8"))

    @staticmethod
    def verify_webhook_signature(payload: bytes, signature_header: str, secret: str) -> bool:
        if not secret or not signature_header:
            return False
        parts = signature_header.split("=")
        raw_sig = parts[1] if len(parts) == 2 else signature_header

        mac = hmac.new(secret.encode("utf-8"), payload, hashlib.sha256)
        expected_sig = mac.hexdigest()

        return hmac.compare_digest(raw_sig, expected_sig)
