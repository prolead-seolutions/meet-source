# ProLead Meet Official SDK Ecosystem

Welcome to the multi-language SDK monorepo for **ProLead Meet** — an enterprise-grade, high-performance WebRTC video conferencing engine with Pion SFU media routing, dynamic ICE/TURN credentials, and AI meeting copilot pipelines.

---

## SDK Catalog & Installation Quickstart

| Language / Framework | Package Name | Installation Command | Key Capabilities |
| :--- | :--- | :--- | :--- |
| **Client Embed** | `@prolead/meet-embed` | `npm install @prolead/meet-embed` | Zero-dependency DOM & iframe frame management, WebRTC event bus |
| **Angular** | `@prolead/meet-angular` | `npm install @prolead/meet-angular` | Standalone `<prolead-meeting>` component, signals & outputs |
| **React** | `@prolead/meet-react` | `npm install @prolead/meet-react` | `<ProLeadMeeting />` React component, hooks & props |
| **Vue 3** | `@prolead/meet-vue` | `npm install @prolead/meet-vue` | `<ProLeadMeeting>` Vue 3 composition API component |
| **Flutter** | `prolead_meet_flutter` | `flutter pub add prolead_meet_flutter` | Native WebRTC signaling channel & in-app webview integration |
| **Node.js / TS** | `@prolead/meet-node` | `npm install @prolead/meet-node` | Cryptographic participant token minting & webhook signature verifier |
| **Go** | `github.com/prolead/meet-go-sdk` | `go get github.com/prolead/meet-go-sdk` | Backend room provisioning, HMAC tokens & webhook validation |
| **Python** | `prolead-meet` | `pip install prolead-meet` | Python client for room management, JWT tokens & webhook verify |
| **Rust** | `prolead-meet` | `cargo add prolead-meet` | Fast, zero-allocation token generation & webhook HMAC verification |

---

## 1. Quick Example: Angular 19+ (`@prolead/meet-angular`)

```html
<prolead-meeting
  [roomUrl]="'https://meet.prolead.io/room/pro-abc-xyz?token=' + participantToken"
  [width]="'100%'"
  [height]="'600px'"
  (leave)="onLeave($event)"
  (ended)="onEnded($event)"
  (caption)="onCaption($event)"
  (quality)="onQuality($event)">
</prolead-meeting>
```

---

## 2. Quick Example: Go (`github.com/prolead/meet-go-sdk`)

```go
client := proleadmeet.NewClient(
    "https://meet.prolead.io/api/v1",
    "pro_secret_production_key_32chars",
    "proj_123",
)

// Generate scoped participant token
token, err := client.GenerateToken("pro-abc-xyz", "Sarah Connor", "speaker", 7200)

// Verify incoming webhook
isValid := client.VerifyWebhookSignature(requestBodyBytes, r.Header.Get("X-ProLead-Signature"))
```

---

## 3. Quick Example: Python (`prolead-meet`)

```python
from prolead_meet import ProLeadMeetClient

client = ProLeadMeetClient(
    api_url="https://meet.prolead.io/api/v1",
    secret="pro_secret_production_key_32chars",
    project_id="proj_123"
)

token = client.generate_token(
    room_code="pro-abc-xyz",
    name="Alex Mercer",
    role="moderator"
)
```

---

## Automated CI/CD Testing & Publishing
All SDK packages are continuously tested on pull requests and commits via `.github/workflows/sdk-matrix.yml` and automatically packaged for release with semantic version tags via `.github/workflows/sdk-release.yml`.
