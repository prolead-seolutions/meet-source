export interface ProLeadEmbedOptions {
  roomUrl: string;
  width?: string;
  height?: string;
  className?: string;
  allowCamera?: boolean;
  allowMicrophone?: boolean;
  allowDisplayCapture?: boolean;
  e2eeKey?: string; // End-to-End Encryption secret key for SFrame
}

export type ProLeadEventType = 'leave' | 'ended' | 'caption' | 'quality' | 'data' | 'error';

export interface ProLeadDataMessageEvent {
  channel: string;
  data: any;
  senderPeerId?: string;
}

export interface ProLeadQualityEvent {
  rtt: number;
  packetLoss: number;
  bitrate: number;
  quality: 'excellent' | 'good' | 'poor';
}

export interface ProLeadCaptionEvent {
  speakerName: string;
  text: string;
  isFinal: boolean;
  roomCode?: string;
}

export interface ProLeadLeaveEvent {
  roomCode?: string;
  peerId?: string;
}

export interface ProLeadEndedEvent {
  roomCode?: string;
}

export class ProLeadFrame {
  private iframe: HTMLIFrameElement;
  private container: HTMLElement;
  private listeners: Map<ProLeadEventType, Set<(payload: any) => void>> = new Map();
  private messageHandler: (event: MessageEvent) => void;

  constructor(target: string | HTMLElement, options: ProLeadEmbedOptions) {
    if (typeof target === 'string') {
      const el = document.querySelector(target);
      if (!el) throw new Error(`Target container not found: ${target}`);
      this.container = el as HTMLElement;
    } else {
      this.container = target;
    }

    this.iframe = document.createElement('iframe');
    this.iframe.src = options.roomUrl;
    this.iframe.style.width = options.width || '100%';
    this.iframe.style.height = options.height || '100%';
    this.iframe.style.border = 'none';
    if (options.className) this.iframe.className = options.className;

    // Feature policy permissions
    const permissions: string[] = [];
    if (options.allowCamera !== false) permissions.push('camera');
    if (options.allowMicrophone !== false) permissions.push('microphone');
    if (options.allowDisplayCapture !== false) permissions.push('display-capture');
    permissions.push('autoplay', 'fullscreen');
    this.iframe.allow = permissions.join('; ');

    this.messageHandler = (event: MessageEvent) => {
      const data = event.data;
      if (!data || typeof data !== 'object') return;

      switch (data.type) {
        case 'PROLEAD_MEET_LEAVE':
          this.emit('leave', { roomCode: data.roomCode, peerId: data.peerId });
          break;
        case 'PROLEAD_MEET_ENDED':
          this.emit('ended', { roomCode: data.roomCode });
          break;
        case 'PROLEAD_MEET_QUALITY':
          this.emit('quality', {
            rtt: data.rtt ?? 0,
            packetLoss: data.packetLoss ?? 0,
            bitrate: data.bitrate ?? 0,
            quality: data.quality ?? 'good'
          });
          break;
        case 'PROLEAD_MEET_DATA':
          this.emit('data', {
            channel: data.channel,
            data: data.data,
            senderPeerId: data.senderPeerId
          });
          break;
        case 'PROLEAD_MEET_CAPTION':
          this.emit('caption', {
            speakerName: data.speakerName,
            text: data.text,
            isFinal: data.isFinal,
            roomCode: data.roomCode
          });
          break;
      }
    };

    window.addEventListener('message', this.messageHandler);
    this.container.appendChild(this.iframe);
  }

  public on(event: 'leave', cb: (e: ProLeadLeaveEvent) => void): this;
  public on(event: 'ended', cb: (e: ProLeadEndedEvent) => void): this;
  public on(event: 'caption', cb: (e: ProLeadCaptionEvent) => void): this;
  public on(event: 'quality', cb: (e: ProLeadQualityEvent) => void): this;
  public on(event: 'data', cb: (e: ProLeadDataMessageEvent) => void): this;
  public on(event: ProLeadEventType, cb: (payload: any) => void): this {
    if (!this.listeners.has(event)) {
      this.listeners.set(event, new Set());
    }
    this.listeners.get(event)!.add(cb);
    return this;
  }

  public off(event: ProLeadEventType, cb: (payload: any) => void): this {
    this.listeners.get(event)?.delete(cb);
    return this;
  }

  public reload(): void {
    if (this.iframe) {
      this.iframe.src = this.iframe.src;
    }
  }

  public sendDataMessage(channel: string, data: any): void {
    if (this.iframe && this.iframe.contentWindow) {
      this.iframe.contentWindow.postMessage({
        type: 'PROLEAD_MEET_SEND_DATA',
        channel,
        data
      }, '*');
    }
  }

  public setE2EEKey(key: string): void {
    if (this.iframe && this.iframe.contentWindow) {
      this.iframe.contentWindow.postMessage({
        type: 'PROLEAD_MEET_SET_E2EE_KEY',
        key
      }, '*');
    }
  }

  private emit(event: ProLeadEventType, payload: any): void {
    this.listeners.get(event)?.forEach(cb => {
      try {
        cb(payload);
      } catch (err) {
        console.error(`Error in ProLeadEmbed listener for ${event}:`, err);
      }
    });
  }

  public destroy(): void {
    window.removeEventListener('message', this.messageHandler);
    this.listeners.clear();
    if (this.iframe.parentNode) {
      this.iframe.parentNode.removeChild(this.iframe);
    }
  }
}
