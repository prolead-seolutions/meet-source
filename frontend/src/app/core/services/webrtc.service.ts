import { Injectable, signal } from '@angular/core';

export interface Participant {
  id: string;
  displayName: string;
  isAudioMuted: boolean;
  isVideoMuted: boolean;
  isScreenSharing: boolean;
  stream?: MediaStream;
}

export interface ChatMessage {
  id: string;
  senderId: string;
  senderName: string;
  content: string;
  timestamp: number;
}

@Injectable({
  providedIn: 'root'
})
export class WebRTCService {
  // Reactive Signals for UI
  readonly localStream = signal<MediaStream | null>(null);
  readonly screenStream = signal<MediaStream | null>(null);
  readonly participants = signal<Participant[]>([]);
  readonly chatMessages = signal<ChatMessage[]>([]);
  readonly isAudioMuted = signal<boolean>(false);
  readonly isVideoMuted = signal<boolean>(false);
  readonly isScreenSharing = signal<boolean>(false);
  readonly connectionState = signal<'disconnected' | 'connecting' | 'connected' | 'error'>('disconnected');

  private ws: WebSocket | null = null;
  private pc: RTCPeerConnection | null = null;
  private myPeerId: string = '';
  private roomCode: string = '';
  private displayName: string = '';
  private screenTrackSender: RTCRtpSender | null = null;

  // Stored remote streams mapped by stream ID or peer
  private remoteStreams = new Map<string, MediaStream>();

  private readonly iceServers: RTCConfiguration = {
    iceServers: [
      { urls: 'stun:stun.l.google.com:19302' },
      { urls: 'stun:stun1.l.google.com:19302' }
    ]
  };

  /**
   * Initializes local camera and microphone stream for preview
   */
  async initLocalMedia(video = true, audio = true): Promise<MediaStream> {
    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        video: video ? { width: { ideal: 1280 }, height: { ideal: 720 } } : false,
        audio: audio ? { echoCancellation: true, noiseSuppression: true } : false
      });
      this.localStream.set(stream);
      this.isAudioMuted.set(!audio);
      this.isVideoMuted.set(!video);
      return stream;
    } catch (err) {
      console.warn('Failed to acquire real media devices, falling back to mock canvas stream:', err);
      const fallbackStream = this.createMockMediaStream();
      this.localStream.set(fallbackStream);
      return fallbackStream;
    }
  }

  /**
   * Fallback stream generator if browser or headless runner has no physical webcam
   */
  private createMockMediaStream(): MediaStream {
    const canvas = document.createElement('canvas');
    canvas.width = 640;
    canvas.height = 360;
    const ctx = canvas.getContext('2d');
    if (ctx) {
      ctx.fillStyle = '#1e1b4b';
      ctx.fillRect(0, 0, 640, 360);
      ctx.fillStyle = '#818cf8';
      ctx.font = '24px Outfit, sans-serif';
      ctx.fillText('Camera Simulated', 220, 180);
    }
    const videoStream = canvas.captureStream(30);

    // Audio context oscillator for audio track
    const audioCtx = new AudioContext();
    const dest = audioCtx.createMediaStreamDestination();
    const osc = audioCtx.createOscillator();
    const gain = audioCtx.createGain();
    gain.gain.value = 0.001; // silent
    osc.connect(gain);
    gain.connect(dest);
    osc.start();

    const mixed = new MediaStream();
    videoStream.getVideoTracks().forEach(t => mixed.addTrack(t));
    dest.stream.getAudioTracks().forEach(t => mixed.addTrack(t));
    return mixed;
  }

  /**
   * Join a room via WebSocket and negotiate WebRTC PeerConnection with Pion SFU
   */
  async joinRoom(roomCode: string, displayName: string, apiKey?: string): Promise<void> {
    this.roomCode = roomCode;
    this.displayName = displayName;
    this.connectionState.set('connecting');

    // Create RTCPeerConnection
    this.pc = new RTCPeerConnection(this.iceServers);

    // Attach local tracks if present
    const stream = this.localStream();
    if (stream) {
      stream.getTracks().forEach(track => {
        if (this.pc) {
          this.pc.addTrack(track, stream);
        }
      });
    }

    // Handle remote tracks from SFU
    this.pc.ontrack = (event) => {
      console.log('[WebRTC] Received remote track:', event.track.kind, event.streams);
      const incomingStream = event.streams[0] || new MediaStream([event.track]);
      
      // Update participant stream
      this.participants.update(list => {
        return list.map(p => {
          if (!p.stream) {
            return { ...p, stream: incomingStream };
          }
          return p;
        });
      });
    };

    // Send local ICE candidates to SFU via WebSocket
    this.pc.onicecandidate = (event) => {
      if (event.candidate && this.ws && this.ws.readyState === WebSocket.OPEN) {
        this.sendWS('candidate', { candidate: event.candidate.toJSON() });
      }
    };

    // Open WebSocket signaling connection
    const wsUrl = `ws://localhost:8080/ws`;
    this.ws = new WebSocket(wsUrl);

    this.ws.onopen = () => {
      this.sendWS('join', {
        room_code: roomCode,
        display_name: displayName,
        api_key: apiKey
      });
    };

    this.ws.onmessage = async (event) => {
      try {
        const msg = JSON.parse(event.data);
        await this.handleWSMessage(msg);
      } catch (e) {
        console.error('[Signaling] Parse error:', e);
      }
    };

    this.ws.onclose = () => {
      this.connectionState.set('disconnected');
    };

    this.ws.onerror = (e) => {
      console.error('[Signaling] WebSocket error:', e);
      this.connectionState.set('error');
    };
  }

  private async handleWSMessage(msg: { type: string; payload: any }): Promise<void> {
    switch (msg.type) {
      case 'room_joined': {
        this.myPeerId = msg.payload.peer_id;
        this.connectionState.set('connected');

        // Populate existing participants
        const existing: Participant[] = (msg.payload.participants || []).map((p: any) => ({
          id: p.id,
          displayName: p.display_name,
          isAudioMuted: p.is_audio_muted,
          isVideoMuted: p.is_video_muted,
          isScreenSharing: p.is_screen_sharing
        }));
        this.participants.set(existing);

        // Initiate WebRTC offer to SFU
        if (this.pc) {
          const offer = await this.pc.createOffer();
          await this.pc.setLocalDescription(offer);
          this.sendWS('offer', { sdp: offer });
        }
        break;
      }

      case 'offer': {
        // SFU renegotiation offer (new tracks added)
        if (this.pc) {
          await this.pc.setRemoteDescription(new RTCSessionDescription(msg.payload.sdp));
          const answer = await this.pc.createAnswer();
          await this.pc.setLocalDescription(answer);
          this.sendWS('answer', { sdp: answer });
        }
        break;
      }

      case 'answer': {
        if (this.pc) {
          await this.pc.setRemoteDescription(new RTCSessionDescription(msg.payload.sdp));
        }
        break;
      }

      case 'candidate': {
        if (this.pc && msg.payload.candidate) {
          await this.pc.addIceCandidate(new RTCIceCandidate(msg.payload.candidate));
        }
        break;
      }

      case 'participant_joined': {
        const p = msg.payload;
        this.participants.update(list => [
          ...list.filter(x => x.id !== p.id),
          {
            id: p.id,
            displayName: p.display_name,
            isAudioMuted: p.is_audio_muted,
            isVideoMuted: p.is_video_muted,
            isScreenSharing: p.is_screen_sharing
          }
        ]);
        break;
      }

      case 'participant_left': {
        const peerId = msg.payload.peer_id;
        this.participants.update(list => list.filter(p => p.id !== peerId));
        break;
      }

      case 'media_state': {
        const state = msg.payload;
        this.participants.update(list =>
          list.map(p => {
            if (p.id === state.peer_id) {
              return {
                ...p,
                isAudioMuted: state.is_audio_muted,
                isVideoMuted: state.is_video_muted,
                isScreenSharing: state.is_screen_sharing
              };
            }
            return p;
          })
        );
        break;
      }

      case 'chat_message': {
        const chat = msg.payload;
        this.chatMessages.update(msgs => [
          ...msgs,
          {
            id: chat.id,
            senderId: chat.sender_id,
            senderName: chat.sender_name,
            content: chat.content,
            timestamp: chat.timestamp
          }
        ]);
        break;
      }
    }
  }

  toggleAudio(): boolean {
    const stream = this.localStream();
    if (!stream) return false;
    const audioTrack = stream.getAudioTracks()[0];
    if (audioTrack) {
      audioTrack.enabled = !audioTrack.enabled;
      const muted = !audioTrack.enabled;
      this.isAudioMuted.set(muted);
      this.broadcastMediaState();
      return !muted;
    }
    return false;
  }

  toggleVideo(): boolean {
    const stream = this.localStream();
    if (!stream) return false;
    const videoTrack = stream.getVideoTracks()[0];
    if (videoTrack) {
      videoTrack.enabled = !videoTrack.enabled;
      const muted = !videoTrack.enabled;
      this.isVideoMuted.set(muted);
      this.broadcastMediaState();
      return !muted;
    }
    return false;
  }

  async startScreenShare(): Promise<void> {
    try {
      const screenStream = await navigator.mediaDevices.getDisplayMedia({
        video: { cursor: 'always' } as any,
        audio: false
      });

      this.screenStream.set(screenStream);
      this.isScreenSharing.set(true);

      const screenTrack = screenStream.getVideoTracks()[0];

      // Add screen track to PeerConnection
      if (this.pc) {
        this.screenTrackSender = this.pc.addTrack(screenTrack, screenStream);
        const offer = await this.pc.createOffer();
        await this.pc.setLocalDescription(offer);
        this.sendWS('offer', { sdp: offer });
      }

      screenTrack.onended = () => {
        this.stopScreenShare();
      };

      this.broadcastMediaState();
    } catch (err) {
      console.warn('Screen share canceled or failed:', err);
    }
  }

  async stopScreenShare(): Promise<void> {
    const stream = this.screenStream();
    if (stream) {
      stream.getTracks().forEach(t => t.stop());
      this.screenStream.set(null);
    }

    if (this.pc && this.screenTrackSender) {
      this.pc.removeTrack(this.screenTrackSender);
      this.screenTrackSender = null;
      const offer = await this.pc.createOffer();
      await this.pc.setLocalDescription(offer);
      this.sendWS('offer', { sdp: offer });
    }

    this.isScreenSharing.set(false);
    this.broadcastMediaState();
  }

  sendChatMessage(content: string): void {
    if (!content.trim()) return;
    this.sendWS('chat_message', { content });
  }

  private broadcastMediaState(): void {
    this.sendWS('media_state', {
      is_audio_muted: this.isAudioMuted(),
      is_video_muted: this.isVideoMuted(),
      is_screen_sharing: this.isScreenSharing()
    });
  }

  private sendWS(type: string, payload: any): void {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify({ type, payload }));
    }
  }

  leaveRoom(): void {
    if (this.localStream()) {
      this.localStream()?.getTracks().forEach(t => t.stop());
      this.localStream.set(null);
    }
    if (this.screenStream()) {
      this.screenStream()?.getTracks().forEach(t => t.stop());
      this.screenStream.set(null);
    }
    if (this.pc) {
      this.pc.close();
      this.pc = null;
    }
    if (this.ws) {
      this.ws.close();
      this.ws = null;
    }
    this.participants.set([]);
    this.chatMessages.set([]);
    this.connectionState.set('disconnected');
    this.isScreenSharing.set(false);
  }
}
