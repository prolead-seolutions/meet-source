import * as crypto from 'crypto';

export interface ProLeadMeetConfig {
  apiKey?: string;
  projectId?: string;
  secret: string;
  apiUrl?: string;
  clientUrl?: string;
}

export interface CreateRoomOptions {
  title: string;
  customCode?: string;
}

export interface Room {
  id: string;
  project_id: string;
  code: string;
  title: string;
  is_active: boolean;
  max_participants: number;
  created_at: string;
}

export interface TokenOptions {
  roomCode: string;
  name: string;
  role?: 'host' | 'speaker' | 'listener';
  recordingAllowed?: boolean;
  ttlSeconds?: number;
}

export interface RoomMetrics {
  room_code: string;
  is_active: boolean;
  duration_seconds: number;
  duration_formatted: string;
  active_participant_count: number;
  total_participants_seen: number;
  participants: Array<{
    peer_id: string;
    display_name: string;
    role: string;
    duration_seconds: number;
    duration_formatted: string;
    is_online: boolean;
  }>;
}

export interface AISummaryResponse {
  room_code: string;
  generated_at: string;
  summary: string;
  key_decisions: string[];
  action_items: Array<{ task: string; owner: string; status: string }>;
  topics_covered: string[];
}

export class ProLeadMeetClient {
  private readonly apiUrl: string;
  private readonly clientUrl: string;
  private readonly apiKey?: string;
  private readonly projectId?: string;
  private readonly secret: string;

  constructor(config: ProLeadMeetConfig) {
    this.apiUrl = (config.apiUrl || 'http://localhost:8085/api/v1').replace(/\/+$/, '');
    this.clientUrl = (config.clientUrl || 'http://localhost:4201').replace(/\/+$/, '');
    this.apiKey = config.apiKey;
    this.projectId = config.projectId;
    this.secret = config.secret;
  }

  private getHeaders(): Record<string, string> {
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      Accept: 'application/json',
      'User-Agent': 'ProLead-Meet-Node-SDK/1.0'
    };
    if (this.apiKey) {
      headers['X-ProLead-Key'] = this.apiKey;
      headers['X-API-Key'] = this.apiKey;
    }
    return headers;
  }

  public async createRoom(options: CreateRoomOptions): Promise<Room> {
    const res = await fetch(`${this.apiUrl}/rooms`, {
      method: 'POST',
      headers: this.getHeaders(),
      body: JSON.stringify({
        project_id: this.projectId,
        title: options.title,
        custom_code: options.customCode
      })
    });
    if (!res.ok) {
      const errText = await res.text();
      throw new Error(`ProLead API error (${res.status}): ${errText}`);
    }
    return res.json() as Promise<Room>;
  }

  public async getRoom(code: string): Promise<Room> {
    const res = await fetch(`${this.apiUrl}/rooms/${encodeURIComponent(code)}`, {
      method: 'GET',
      headers: this.getHeaders()
    });
    if (!res.ok) throw new Error(`Failed to get room (${res.status})`);
    return res.json() as Promise<Room>;
  }

  public async closeRoom(code: string): Promise<void> {
    const res = await fetch(`${this.apiUrl}/rooms/${encodeURIComponent(code)}`, {
      method: 'DELETE',
      headers: this.getHeaders()
    });
    if (!res.ok) throw new Error(`Failed to close room (${res.status})`);
  }

  public generateToken(options: TokenOptions): string {
    if (!this.secret) throw new Error('Secret is required to generate participant token');
    const role = options.role || 'speaker';
    const ttl = options.ttlSeconds || 7200;

    const claims = {
      project_id: this.projectId,
      room_code: options.roomCode.toLowerCase().trim(),
      name: options.name,
      role,
      recording_allowed: !!options.recordingAllowed,
      exp: Math.floor(Date.now() / 1000) + ttl
    };

    const payloadB64 = Buffer.from(JSON.stringify(claims)).toString('base64url');
    const signature = crypto
      .createHmac('sha256', this.secret)
      .update(payloadB64)
      .digest('base64url');

    return `plt_${payloadB64}.${signature}`;
  }

  public buildRoomUrl(roomCode: string, token?: string, queryParams?: Record<string, string>): string {
    const url = new URL(`${this.clientUrl}/room/${roomCode}`);
    if (token) url.searchParams.set('token', token);
    if (queryParams) {
      for (const [k, v] of Object.entries(queryParams)) {
        url.searchParams.set(k, v);
      }
    }
    return url.toString();
  }

  public async getRoomMetrics(roomCode: string): Promise<RoomMetrics> {
    const res = await fetch(`${this.apiUrl}/rooms/${encodeURIComponent(roomCode)}/metrics`, {
      method: 'GET',
      headers: this.getHeaders()
    });
    if (!res.ok) throw new Error(`Failed to get metrics (${res.status})`);
    return res.json() as Promise<RoomMetrics>;
  }

  public async generateAISummary(roomCode: string, transcripts: string[], chatMessages: string[]): Promise<AISummaryResponse> {
    const res = await fetch(`${this.apiUrl}/meetings/summary`, {
      method: 'POST',
      headers: this.getHeaders(),
      body: JSON.stringify({
        room_code: roomCode,
        transcripts,
        chat_messages: chatMessages
      })
    });
    if (!res.ok) throw new Error(`Failed to generate AI summary (${res.status})`);
    return res.json() as Promise<AISummaryResponse>;
  }

  public static verifyWebhookSignature(payload: string | Buffer, signatureHeader: string, secret: string): boolean {
    if (!secret || !signatureHeader) return false;
    const parts = signatureHeader.split('=');
    const rawSig = parts.length === 2 ? parts[1] : signatureHeader;

    const computed = crypto
      .createHmac('sha256', secret)
      .update(payload)
      .digest('hex');

    const bufA = Buffer.from(rawSig, 'utf8');
    const bufB = Buffer.from(computed, 'utf8');
    if (bufA.length !== bufB.length) return false;

    return crypto.timingSafeEqual(bufA, bufB);
  }
}
