# Security Policy

## Supported Versions

| Version | Supported          | Security Updates |
| ------- | ------------------ | ---------------- |
| 1.x.x   | :white_check_mark: | Immediate SLA    |
| < 1.0.0 | :x:                | Deprecated       |

---

## Reporting a Vulnerability

ProLead Meet powers enterprise real-time audio/video communications. Security issues concerning media streams, SFU infrastructure, signaling, or SDK embeds should be reported confidentially:

### Disclosure Channels
- **Email**: `security@prolead.io`
- **GitHub Advisories**: Private vulnerability reports via GitHub Security Advisories for `prolead-meet`.

### Response SLAs
- **Acknowledgment**: Within **24 hours**
- **Triage & Classification**: Within **72 hours**
- **Emergency Patch Delivery**: Within **7 days**

---

## Media & Signaling Security Architecture

### 1. WebRTC Encryption (DTLS-SRTP)
- **Zero Cleartext Media**: All RTP audio and video packets are encrypted in transit via DTLS 1.2/1.3 and SRTP (AES_CM_128_HMAC_SHA1_80 and AEAD_AES_128_GCM).
- **Forward Secrecy**: Ephemeral Diffie-Hellman key exchange ensures past sessions cannot be decrypted if keys are compromised.

### 2. SFU Isolation & Memory Safety
- **Pion WebRTC Core**: Written in Go, eliminating buffer overflow and memory corruption classes common in native C/C++ WebRTC stacks.
- **Participant Isolation**: Rooms are strictly compartmentalized in memory with mutex synchronization, preventing cross-room media leakage.
- **Capacity Enforcement**: Hard room capacity caps prevent resource exhaustion attacks.

### 3. Webhook Delivery Security
- **HMAC-SHA256 Signatures**: All outgoing webhook payloads include `X-ProLead-Signature-256: sha256=<hex>` computed against the shared webhook secret.
- **Replay Protection**: Timestamps in payload headers prevent replay attacks.
- **Circuit Breaker**: Webhook dispatchers employ exponential backoff and circuit breakers to prevent denial of service.

### 4. SDK Embed Security
- Sandboxed iframe support (`allow="camera; microphone; display-capture"`) and origin-verified `postMessage` protocol.
