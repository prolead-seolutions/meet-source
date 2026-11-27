# ProLead Meet SDKs

Official, production-grade SDKs for **ProLead Meet** across server-side backends and client frontends.

---

## SDK Catalog

| Language / Framework | Package Name | Directory | Target / Use Case |
|---|---|---|---|
| **Go** | `github.com/prolead/meet-go-sdk` | [`sdks/go`](./go) | Backend Server & Services |
| **TypeScript / Node.js** | `@prolead/meet-node` | [`sdks/typescript`](./typescript) | Node.js, Express, NestJS Server |
| **Python** | `prolead-meet` | [`sdks/python`](./python) | Python, FastAPI, Django, Flask |
| **Rust** | `prolead-meet` | [`sdks/rust`](./rust) | Rust Services (Actix, Axum, Tokio) |
| **Client Embed (Web)** | `@prolead/meet-embed` | [`sdks/client-embed`](./client-embed) | Vanilla JS, Custom Web Embeds |
| **React** | `@prolead/meet-react` | [`sdks/react`](./react) | React 18 / Next.js Component |
| **Angular** | `@prolead/meet-angular` | [`sdks/angular`](./angular) | Angular 17/18 Standalone Component |
| **Vue** | `@prolead/meet-vue` | [`sdks/vue`](./vue) | Vue 3 Component |
| **Flutter** | `prolead_meet_flutter` | [`sdks/flutter`](./flutter) | Flutter Mobile (Android/iOS) & Web |

---

## 1. Quickstarts

### Go
```go
import "github.com/prolead/meet-go-sdk"

client := proleadmeet.New(proleadmeet.Config{
    APIKey:    "plk_live_...",
    ProjectID: "proj-123",
    Secret:    "your-hmac-secret",
})

// Mint scoped participant token
token, _ := client.GenerateToken(proleadmeet.ParticipantTokenOptions{
    RoomCode: "pro-eng-review",
    Name:     "Alice",
    Role:     "host",
})

roomURL := client.BuildRoomURL("pro-eng-review", token, nil)
```

### TypeScript / Node.js
```typescript
import { ProLeadMeetClient } from '@prolead/meet-node';

const client = new ProLeadMeetClient({
  apiKey: 'plk_live_...',
  projectId: 'proj-123',
  secret: 'your-hmac-secret'
});

const token = client.generateToken({
  roomCode: 'pro-eng-review',
  name: 'Bob',
  role: 'speaker'
});
```

### Python
```python
from prolead_meet import ProLeadMeetClient

client = ProLeadMeetClient(
    api_key="plk_live_...",
    project_id="proj-123",
    secret="your-hmac-secret"
)

token = client.generate_token(
    room_code="pro-eng-review",
    name="Charlie",
    role="speaker"
)
```

### Rust
```rust
use prolead_meet::ProLeadMeetClient;

let client = ProLeadMeetClient::new("your-hmac-secret")
    .with_project_id("proj-123")
    .with_api_key("plk_live_...");

let token = client.generate_token("pro-eng-review", "Ferris", "speaker", true, 7200)?;
```

### React
```tsx
import { ProLeadMeeting } from '@prolead/meet-react';

export function MeetingPage() {
  return (
    <ProLeadMeeting
      roomUrl="http://localhost:4201/room/pro-test?token=plt_..."
      onEnded={(e) => console.log('Meeting concluded', e.roomCode)}
      onCaption={(cap) => console.log(`${cap.speakerName}: ${cap.text}`)}
    />
  );
}
```

### Angular
```html
<prolead-meeting
  [roomUrl]="roomUrl"
  (ended)="onMeetingEnded($event)"
  (caption)="onLiveCaption($event)">
</prolead-meeting>
```

### Vue
```vue
<template>
  <ProLeadMeeting
    :room-url="roomUrl"
    @ended="handleEnded"
    @caption="handleCaption"
  />
</template>
<script setup>
import { ProLeadMeeting } from '@prolead/meet-vue';
</script>
```

### Flutter
```dart
import 'package:prolead_meet_flutter/prolead_meet_flutter.dart';

final client = ProLeadMeetClient(
  secret: 'your-hmac-secret',
  projectId: 'proj-123',
);

final token = client.generateToken(
  roomCode: 'pro-flutter',
  name: 'DartUser',
);

final roomUrl = client.buildRoomUrl(roomCode: 'pro-flutter', token: token);
```
