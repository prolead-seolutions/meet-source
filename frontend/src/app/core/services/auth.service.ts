import { Injectable, inject, signal, computed } from '@angular/core';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Observable, tap } from 'rxjs';
import { environment } from '../../../environments/environment';

export interface AuthUser {
  id: string;
  email: string;
  name: string;
  role: string;
  created_at: string;
}

export interface AuthResponse {
  user: AuthUser;
  token: string;
}

const SESSION_KEY = 'prolead_session_token';

@Injectable({
  providedIn: 'root'
})
export class AuthService {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = environment.apiBaseUrl;

  readonly sessionToken = signal<string>(
    typeof localStorage !== 'undefined' ? localStorage.getItem(SESSION_KEY) || '' : ''
  );
  readonly currentUser = signal<AuthUser | null>(null);
  readonly isAuthenticated = computed(() => !!this.sessionToken());

  login(email: string, password: string): Observable<AuthResponse> {
    return this.http.post<AuthResponse>(`${this.baseUrl}/auth/login`, { email, password }).pipe(
      tap(res => this.setSession(res.token, res.user))
    );
  }

  register(name: string, email: string, password: string): Observable<AuthResponse> {
    return this.http.post<AuthResponse>(`${this.baseUrl}/auth/register`, { name, email, password }).pipe(
      tap(res => this.setSession(res.token, res.user))
    );
  }

  loadMe(): Observable<{ user: AuthUser }> {
    const headers = new HttpHeaders({ Authorization: `Bearer ${this.sessionToken()}` });
    return this.http.get<{ user: AuthUser }>(`${this.baseUrl}/auth/me`, { headers }).pipe(
      tap(res => this.currentUser.set(res.user))
    );
  }

  logout(): void {
    this.sessionToken.set('');
    this.currentUser.set(null);
    if (typeof localStorage !== 'undefined') {
      localStorage.removeItem(SESSION_KEY);
    }
  }

  private setSession(token: string, user: AuthUser): void {
    this.sessionToken.set(token);
    this.currentUser.set(user);
    if (typeof localStorage !== 'undefined') {
      localStorage.setItem(SESSION_KEY, token);
    }
  }
}
