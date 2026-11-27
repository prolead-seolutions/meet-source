import { Injectable, inject, signal } from '@angular/core';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Observable } from 'rxjs';
import { environment } from '../../../environments/environment';

export interface Project {
  id: string;
  name: string;
  organization: string;
  webhook_url?: string;
  is_active: boolean;
  created_at: string;
  api_keys?: APIKey[];
}

export interface APIKey {
  id: string;
  project_id: string;
  name: string;
  key_prefix: string;
  role: string;
  is_active: boolean;
  last_used_at?: string;
  created_at: string;
}

export interface GenerateKeyResponse {
  raw_key: string;
  api_key: APIKey;
}

export interface Room {
  id: string;
  project_id: string;
  code: string;
  title: string;
  is_active: boolean;
  max_participants?: number;
  created_at: string;
}

export interface ParticipantTokenResponse {
  token: string;
  expires_in_seconds: number;
}

export interface WebhookTestResult {
  status: string;
  status_code?: number;
  duration_ms: number;
  url: string;
  error?: string;
}

export interface DeadLetterEvent {
  id: string;
  event_id: string;
  type: string;
  webhook_url: string;
  payload: string;
  status_code: number;
  last_error: string;
  attempts: number;
  failed_at: string;
}

@Injectable({
  providedIn: 'root'
})
export class ApiService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = environment.apiBaseUrl;

  // Fix #11: Manage active API key in localStorage
  readonly activeApiKey = signal<string>(localStorage.getItem('prolead_api_key') || '');

  setActiveApiKey(key: string): void {
    const trimmed = key.trim();
    this.activeApiKey.set(trimmed);
    if (trimmed) {
      localStorage.setItem('prolead_api_key', trimmed);
    } else {
      localStorage.removeItem('prolead_api_key');
    }
  }

  private getHeaders(overrideKey?: string): HttpHeaders {
    let headers = new HttpHeaders();
    const key = overrideKey || this.activeApiKey();
    if (key) {
      headers = headers.set('X-API-Key', key);
    }
    const sessionToken =
      typeof localStorage !== 'undefined' ? localStorage.getItem('prolead_session_token') || '' : '';
    if (sessionToken) {
      headers = headers.set('Authorization', `Bearer ${sessionToken}`);
    }
    return headers;
  }

  getProjects(): Observable<Project[]> {
    return this.http.get<Project[]>(`${this.baseUrl}/projects`, { headers: this.getHeaders() });
  }

  getProject(id: string): Observable<Project> {
    return this.http.get<Project>(`${this.baseUrl}/projects/${id}`, { headers: this.getHeaders() });
  }

  createProject(name: string, organization: string, webhookUrl?: string): Observable<Project> {
    return this.http.post<Project>(
      `${this.baseUrl}/projects`,
      { name, organization, webhook_url: webhookUrl },
      { headers: this.getHeaders() }
    );
  }

  getProjectKeys(projectId: string): Observable<APIKey[]> {
    return this.http.get<APIKey[]>(`${this.baseUrl}/projects/${projectId}/keys`, { headers: this.getHeaders() });
  }

  generateKey(projectId: string, name: string, role = 'admin'): Observable<GenerateKeyResponse> {
    return this.http.post<GenerateKeyResponse>(
      `${this.baseUrl}/projects/${projectId}/keys`,
      { name, role },
      { headers: this.getHeaders() }
    );
  }

  revokeKey(keyId: string): Observable<{ status: string }> {
    return this.http.delete<{ status: string }>(`${this.baseUrl}/keys/${keyId}`, { headers: this.getHeaders() });
  }

  createRoom(projectId: string, title?: string, customCode?: string): Observable<Room> {
    return this.http.post<Room>(
      `${this.baseUrl}/rooms`,
      { project_id: projectId, title, custom_code: customCode },
      { headers: this.getHeaders() }
    );
  }

  getRoom(code: string): Observable<Room> {
    return this.http.get<Room>(`${this.baseUrl}/rooms/${code}`);
  }

  listRooms(projectId?: string): Observable<Room[]> {
    const url = projectId ? `${this.baseUrl}/rooms?project_id=${projectId}` : `${this.baseUrl}/rooms`;
    return this.http.get<Room[]>(url, { headers: this.getHeaders() });
  }

  // Fix #14: Room Close API call
  closeRoom(code: string): Observable<{ code: string; status: string }> {
    return this.http.post<{ code: string; status: string }>(
      `${this.baseUrl}/rooms/${code}/close`,
      {},
      { headers: this.getHeaders() }
    );
  }

  getICEServers(userId?: string): Observable<{ ice_servers: RTCIceServer[] }> {
    const url = userId ? `${this.baseUrl}/ice-servers?user_id=${userId}` : `${this.baseUrl}/ice-servers`;
    return this.http.get<{ ice_servers: RTCIceServer[] }>(url);
  }

  generateMeetingSummary(roomCode: string, transcripts: string[], chatMessages: string[]): Observable<{
    room_code: string;
    generated_at: string;
    summary: string;
    key_decisions: string[];
    action_items: { task: string; owner: string; status: string }[];
  }> {
    return this.http.post<any>(
      `${this.baseUrl}/meetings/summary`,
      { room_code: roomCode, transcripts, chat_messages: chatMessages },
      { headers: this.getHeaders() }
    );
  }

  generateParticipantToken(
    projectId: string,
    roomCode: string,
    name: string,
    role = 'speaker',
    ttlHours = 2
  ): Observable<ParticipantTokenResponse> {
    return this.http.post<ParticipantTokenResponse>(
      `${this.baseUrl}/projects/${projectId}/tokens`,
      { room_code: roomCode, name, role, ttl_hours: ttlHours },
      { headers: this.getHeaders() }
    );
  }

  testWebhook(projectId: string): Observable<WebhookTestResult> {
    return this.http.post<WebhookTestResult>(
      `${this.baseUrl}/projects/${projectId}/webhooks/test`,
      {},
      { headers: this.getHeaders() }
    );
  }

  getDeadLetterEvents(): Observable<DeadLetterEvent[]> {
    return this.http.get<DeadLetterEvent[]>(
      `${this.baseUrl}/webhooks/dlq`,
      { headers: this.getHeaders() }
    );
  }

  replayDeadLetterEvent(id: string): Observable<any> {
    return this.http.post<any>(
      `${this.baseUrl}/webhooks/dlq/${id}/replay`,
      {},
      { headers: this.getHeaders() }
    );
  }
}
