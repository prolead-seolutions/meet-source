import { Injectable, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';

export interface Project {
  id: string;
  name: string;
  organization: string;
  webhook_url?: string;
  is_active: boolean;
  created_at: string;
  api_keys?: APIKey[];
  rooms?: Room[];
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
  created_at: string;
}

@Injectable({
  providedIn: 'root'
})
export class ApiService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = 'http://localhost:8080/api/v1';

  getProjects(): Observable<Project[]> {
    return this.http.get<Project[]>(`${this.baseUrl}/projects`);
  }

  getProject(id: string): Observable<Project> {
    return this.http.get<Project>(`${this.baseUrl}/projects/${id}`);
  }

  createProject(name: string, organization: string, webhookUrl?: string): Observable<Project> {
    return this.http.post<Project>(`${this.baseUrl}/projects`, {
      name,
      organization,
      webhook_url: webhookUrl
    });
  }

  getProjectKeys(projectId: string): Observable<APIKey[]> {
    return this.http.get<APIKey[]>(`${this.baseUrl}/projects/${projectId}/keys`);
  }

  generateKey(projectId: string, name: string, role = 'admin'): Observable<GenerateKeyResponse> {
    return this.http.post<GenerateKeyResponse>(`${this.baseUrl}/projects/${projectId}/keys`, {
      name,
      role
    });
  }

  revokeKey(keyId: string): Observable<{ status: string }> {
    return this.http.delete<{ status: string }>(`${this.baseUrl}/keys/${keyId}`);
  }

  createRoom(projectId: string, title?: string, customCode?: string): Observable<Room> {
    return this.http.post<Room>(`${this.baseUrl}/rooms`, {
      project_id: projectId,
      title,
      custom_code: customCode
    });
  }

  getRoom(code: string): Observable<Room> {
    return this.http.get<Room>(`${this.baseUrl}/rooms/${code}`);
  }

  listRooms(projectId?: string): Observable<Room[]> {
    const url = projectId ? `${this.baseUrl}/rooms?project_id=${projectId}` : `${this.baseUrl}/rooms`;
    return this.http.get<Room[]>(url);
  }

  getICEServers(userId?: string): Observable<{ ice_servers: RTCIceServer[] }> {
    const url = userId ? `${this.baseUrl}/ice-servers?user_id=${userId}` : `${this.baseUrl}/ice-servers`;
    return this.http.get<{ ice_servers: RTCIceServer[] }>(url);
  }
}
