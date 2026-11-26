import { Injectable } from '@angular/core';
import { environment } from '../../../environments/environment';

export interface SignalingHandlers {
  onOpen: () => void;
  onMessage: (msg: { type: string; payload: any }) => Promise<void> | void;
  onClose: () => void;
  onError: (err: Event) => void;
}

@Injectable({
  providedIn: 'root'
})
export class SignalingService {
  private ws: WebSocket | null = null;

  buildUrl(apiKey?: string, token?: string): string {
    let wsUrl = environment.wsBaseUrl;
    const queryParams: string[] = [];
    if (apiKey) {
      queryParams.push(`api_key=${encodeURIComponent(apiKey)}`);
    }
    if (token) {
      queryParams.push(`token=${encodeURIComponent(token)}`);
    }
    if (queryParams.length > 0) {
      const sep = wsUrl.includes('?') ? '&' : '?';
      wsUrl = `${wsUrl}${sep}${queryParams.join('&')}`;
    }
    return wsUrl;
  }

  connect(wsUrl: string, handlers: SignalingHandlers): void {
    this.close();
    this.ws = new WebSocket(wsUrl);

    this.ws.onopen = () => handlers.onOpen();

    this.ws.onmessage = async (event) => {
      try {
        const raw = typeof event.data === 'string' ? event.data : '';
        const lines = raw.split('\n').map(l => l.trim()).filter(l => l.length > 0);
        for (const line of lines) {
          const msg = JSON.parse(line);
          await handlers.onMessage(msg);
        }
      } catch (e) {
        console.error('[Signaling] Parse error:', e);
      }
    };

    this.ws.onclose = () => handlers.onClose();
    this.ws.onerror = (e) => handlers.onError(e);
  }

  send(type: string, payload: any): void {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify({ type, payload }));
    }
  }

  close(): void {
    if (this.ws) {
      this.ws.onclose = null;
      this.ws.onerror = null;
      this.ws.onmessage = null;
      this.ws.onopen = null;
      this.ws.close();
      this.ws = null;
    }
  }
}
