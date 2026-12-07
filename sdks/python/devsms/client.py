from __future__ import annotations

import json
from dataclasses import dataclass
from typing import Any, Optional
from urllib import error, request

DEFAULT_BASE_URL = "https://devtext.site"


class DevSMSError(Exception):
    def __init__(
        self,
        message: str,
        status_code: int = 0,
        details: Optional[dict[str, Any]] = None,
    ) -> None:
        super().__init__(message)
        self.status_code = status_code
        self.details = details or {}


@dataclass(frozen=True)
class SendSMSResponse:
    message_id: str
    status: str
    to: str
    message: str
    correlation_id: Optional[str]
    provider_reference: Optional[str]
    created_at: Optional[str]
    updated_at: Optional[str]

    @classmethod
    def from_api_payload(cls, payload: dict[str, Any]) -> "SendSMSResponse":
        return cls(
            message_id=str(payload.get("id", "")),
            status=str(payload.get("status", "")),
            to=str(payload.get("to_number", "")),
            message=str(payload.get("message", "")),
            correlation_id=payload.get("correlation_id"),
            provider_reference=payload.get("provider_reference"),
            created_at=payload.get("created_at"),
            updated_at=payload.get("updated_at"),
        )


class DevSMSClient:
    def __init__(self, api_key: str, base_url: str = DEFAULT_BASE_URL, timeout: int = 30) -> None:
        if not str(api_key or "").strip():
            raise DevSMSError("api_key is required")

        self.api_key = str(api_key).strip()
        self.base_url = str(base_url or DEFAULT_BASE_URL).rstrip("/")
        self.timeout = timeout

    def send(
        self,
        *,
        to: str,
        message: str,
        correlation_id: Optional[str] = None,
    ) -> SendSMSResponse:
        if not str(to or "").strip():
            raise DevSMSError("to is required")
        if not str(message or "").strip():
            raise DevSMSError("message is required")

        payload: dict[str, Any] = {
            "to": str(to).strip(),
            "message": str(message).strip(),
        }
        if str(correlation_id or "").strip():
            payload["correlation_id"] = str(correlation_id).strip()

        body = json.dumps(payload).encode("utf-8")
        req = request.Request(
            url=f"{self.base_url}/v1/sms/send",
            data=body,
            method="POST",
            headers={
                "Content-Type": "application/json",
                "X-API-Key": self.api_key,
            },
        )

        try:
            with request.urlopen(req, timeout=self.timeout) as response:
                raw = response.read().decode("utf-8")
                parsed = json.loads(raw) if raw else {}
                return SendSMSResponse.from_api_payload(parsed)
        except error.HTTPError as exc:
            raw = exc.read().decode("utf-8")
            details = json.loads(raw) if raw else {}
            raise DevSMSError(
                details.get("error", f"DevSMS request failed with status {exc.code}"),
                status_code=exc.code,
                details=details,
            ) from exc
        except error.URLError as exc:
            raise DevSMSError(str(exc.reason), status_code=0) from exc
