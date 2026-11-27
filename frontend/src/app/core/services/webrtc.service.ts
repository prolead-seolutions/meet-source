import { Injectable, inject, signal } from '@angular/core';
import { ApiService } from './api.service';
import { SignalingService } from './signaling.service';
import { CaptionsService } from './captions.service';
import { RecordingService } from './recording.service';
import { MediaEffectsService } from './media-effects.service';
import { QualityTelemetryService } from './quality-telemetry.service';
import { firstValueFrom } from 'rxjs';
import { environment } from '../../../environments/environment';

export interface Participant {
  id: string;
  displayName: string;
  isAudioMuted: boolean;
  isVideoMuted: boolean;
  isScreenSharing: boolean;
  stream?: MediaStream;
  isSpeaking?: boolean;
  isHandRaised?: boolean;
  reaction?: string | null;
  isHost?: boolean;
}

export interface ChatMessage {
  id: string;
  senderId: string;
  senderName: string;
  content: string;
  timestamp: number;
}

export interface ActiveScreenShare {
  peerId: string;
  displayName: string;
  isLocal: boolean;
  stream: MediaStream;
}

export interface WhiteboardStroke {
  type: string; // 'stroke' | 'clear' | 'share' | 'mode_change'
  prevX?: number;
  prevY?: number;
  currX?: number;
  currY?: number;
  fromX?: number;
  fromY?: number;
  toX?: number;
  toY?: number;
  prev_x?: number;
  prev_y?: number;
  curr_x?: number;
  curr_y?: number;
  color?: string;
  width?: number;
  size?: number;
  isEraser?: boolean;
  isSharing?: boolean;
  is_sharing?: boolean;
  sharerId?: string;
  sharer_id?: string;
  sharerName?: string;
  sharer_name?: string;
  userName?: string;
  user_name?: string;
  collaborationMode?: 'everyone' | 'presenter';
  collaboration_mode?: 'everyone' | 'presenter';
}

export interface PollOption {
  id: number;
  text: string;
  votes: number;
}

export interface Poll {
  id: string;
  question: string;
  options: PollOption[];
  creatorId: string;
  hasVoted?: boolean;
  userVotedOptionId?: number;
}

@Injectable({
  providedIn: 'root'
})
export class WebRTCService {
  private readonly api = inject(ApiService);
  private readonly signaling = inject(SignalingService);
  private readonly captions = inject(CaptionsService);
  private readonly recording = inject(RecordingService);
  private readonly mediaEffects = inject(MediaEffectsService);
  private readonly telemetry = inject(QualityTelemetryService);

  // Reactive Signals for UI
  readonly localStream = signal<MediaStream | null>(null);
  readonly screenStream = signal<MediaStream | null>(null);
  readonly participants = signal<Participant[]>([]);
  readonly chatMessages = signal<ChatMessage[]>([]);
  readonly isAudioMuted = signal<boolean>(false);
  readonly isVideoMuted = signal<boolean>(false);
  readonly isScreenSharing = signal<boolean>(false);
  readonly connectionState = signal<'disconnected' | 'connecting' | 'connected' | 'reconnecting' | 'error'>('disconnected');

  // Real-time Audio Level & Active Speaker Tracking
  readonly localAudioLevel = signal<number>(0);
  readonly activeSpeakerId = signal<string | null>(null);

  // Call Recording (delegated to RecordingService)
  readonly isRecording = this.recording.isRecording;
  readonly recordingDuration = this.recording.recordingDuration;

  // Closed Captions & Speech-to-Text (delegated to CaptionsService)
  readonly isCaptionsEnabled = this.captions.isCaptionsEnabled;
  readonly currentCaption = this.captions.currentCaption;
  readonly capturedTranscripts = this.captions.capturedTranscripts;

  // Collaborative Whiteboard
  readonly isWhiteboardActive = signal<boolean>(false);
  readonly whiteboardStroke = signal<WhiteboardStroke | null>(null);
  readonly isWhiteboardShared = signal<boolean>(false);
  readonly whiteboardSharerId = signal<string | null>(null);
  readonly whiteboardSharerName = signal<string | null>(null);
  readonly whiteboardCollaborationMode = signal<'everyone' | 'presenter'>('everyone');

  // Live In-Call Polls
  readonly activePoll = signal<Poll | null>(null);

  // Fix #20: pending knock request (shown to host as a modal)
  readonly pendingKnock = signal<{ knocker_id: string; knocker_name: string; message?: string } | null>(null);

  // In-call Live Reactions
  readonly incomingReaction = signal<{ peerId: string; senderName: string; emoji: string; id: number } | null>(null);

  // Fix #6: Host status signal
  readonly isHost = signal<boolean>(false);
  // HTML Disconnection & Notice Dialog (Zero js alerts)
  readonly disconnectionNotice = signal<{ title: string; message: string; type: 'info' | 'warning' | 'error' } | null>(null);

  // Multi-Screen Sharing: Tracks all active screen shares (local and remote)
  readonly activeScreenShares = signal<ActiveScreenShare[]>([]);

  // Gap #5: track which remote participant is sharing screen (kept for legacy bindings)
  readonly remoteScreenSharePeerId = signal<string | null>(null);
  readonly remoteScreenStream = signal<MediaStream | null>(null);

  // Virtual Background Blur ('none' | 'blur' | 'heavy')
  readonly backgroundBlurMode = this.mediaEffects.backgroundBlurMode;

  // Security Watermark
  readonly isWatermarkEnabled = signal<boolean>(false);
  readonly watermarkText = signal<string>('');

  // WebRTC Quality Telemetry (delegated to QualityTelemetryService)
  readonly networkQuality = this.telemetry.networkQuality;

  // Breakout Rooms
  readonly breakoutRooms = signal<{ id: string; name: string; roomCode: string }[]>([]);
  readonly currentBreakoutRoom = signal<string | null>(null);

  // Multi-Language Captions (delegated to CaptionsService)
  readonly captionLanguage = this.captions.captionLanguage;
  readonly translatedCaption = this.captions.translatedCaption;

  private pc: RTCPeerConnection | null = null;
  private myPeerId: string = '';
  getMyPeerId(): string { return this.myPeerId; }
  getDisplayName(): string { return this.displayName; }

  addOrUpdateScreenShare(peerId: string, displayName: string, isLocal: boolean, stream: MediaStream): void {
    this.activeScreenShares.update(shares => {
      const idx = shares.findIndex(s => s.peerId === peerId);
      const entry: ActiveScreenShare = { peerId, displayName, isLocal, stream };
      if (idx >= 0) {
        const copy = [...shares];
        copy[idx] = entry;
        return copy;
      }
      return [...shares, entry];
    });
    if (!isLocal) {
      this.remoteScreenSharePeerId.set(peerId);
      this.remoteScreenStream.set(stream);
    }
  }

  removeScreenShare(peerId: string): void {
    this.activeScreenShares.update(shares => shares.filter(s => s.peerId !== peerId));
    if (this.remoteScreenSharePeerId() === peerId) {
      const remainingRemote = this.activeScreenShares().find(s => !s.isLocal);
      if (remainingRemote) {
        this.remoteScreenSharePeerId.set(remainingRemote.peerId);
        this.remoteScreenStream.set(remainingRemote.stream);
      } else {
        this.remoteScreenSharePeerId.set(null);
        this.remoteScreenStream.set(null);
      }
    }
  }
  private roomCode: string = '';
  private displayName: string = '';
  private currentToken?: string;
  private statsInterval: any = null;
  private screenTrackSender: RTCRtpSender | null = null;
  private screenAudioSender: RTCRtpSender | null = null;
  // Screen share stream ID — broadcast to peers so they can route the track correctly
  private screenStreamId: string | null = null;
  // Map of peerID -> their screen share stream ID (received via WS)
  private peerScreenStreamIds = new Map<string, string>();
  // onnegotiationneeded glare resolution flags
  private makingOffer = false;
  private initialHandshakeDone = false;

  // Gap #10: silence decay timer for active speaker reset
  private activeSpeakerResetTimer: any = null;
  // Gap #5: map stream ID -> peer ID for remote screen shares
  private remoteStreamPeerMap = new Map<string, string>();
  private receivedRemoteStreams = new Map<string, MediaStream>();

  // Fix #10: ICE candidate buffer for early arrivals
  private pendingRemoteCandidates: RTCIceCandidateInit[] = [];

  // Fix #13: Reconnection state
  private reconnectAttempts = 0;
  private isLeaving = false;
  private currentRoomCode = '';
  private currentDisplayName = '';
  private currentApiKey?: string;

  // Audio Analysis
  private audioContext: AudioContext | null = null;
  private localAnalyser: AnalyserNode | null = null;
  private audioAnimFrame: number | null = null;

  // Video processing for Virtual Background Blur
  private rawMediaStream: MediaStream | null = null;
  private processedStream: MediaStream | null = null;

  private defaultIceServers: RTCConfiguration = {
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
      this.rawMediaStream = stream;
      this.localStream.set(stream);
      this.isAudioMuted.set(!audio);
      this.isVideoMuted.set(!video);

      if (audio) {
        this.setupAudioAnalysis(stream);
      }
      return stream;
    } catch (err) {
      console.warn('Failed to acquire real media devices, falling back to mock canvas stream:', err);
      const fallbackStream = this.createMockMediaStream();
      this.rawMediaStream = fallbackStream;
      this.localStream.set(fallbackStream);
      this.setupAudioAnalysis(fallbackStream);
      return fallbackStream;
    }
  }

  private setupAudioAnalysis(stream: MediaStream): void {
    try {
      const audioTracks = stream.getAudioTracks();
      if (audioTracks.length === 0) return;

      if (!this.audioContext) {
        const AudioContextClass = window.AudioContext || (window as any).webkitAudioContext;
        this.audioContext = new AudioContextClass();
      }

      if (this.audioContext.state === 'suspended') {
        this.audioContext.resume();
      }

      const source = this.audioContext.createMediaStreamSource(stream);
      this.localAnalyser = this.audioContext.createAnalyser();
      this.localAnalyser.fftSize = 64;
      source.connect(this.localAnalyser);

      const dataArray = new Uint8Array(this.localAnalyser.frequencyBinCount);

      const checkVolume = () => {
        if (!this.localAnalyser) return;
        this.localAnalyser.getByteFrequencyData(dataArray);

        let sum = 0;
        for (let i = 0; i < dataArray.length; i++) {
          sum += dataArray[i];
        }
        const avg = sum / dataArray.length;
        const normalized = Math.min(100, Math.round((avg / 128) * 100));

        if (!this.isAudioMuted()) {
          this.localAudioLevel.set(normalized);
          if (normalized > 25) {
            // Gap #10: set active speaker and reset silence-decay timer
            this.activeSpeakerId.set(this.myPeerId || 'local');
            if (this.activeSpeakerResetTimer) {
              clearTimeout(this.activeSpeakerResetTimer);
              this.activeSpeakerResetTimer = null;
            }
          } else if (this.activeSpeakerId() === (this.myPeerId || 'local')) {
            // Gap #10: start silence decay — clear active speaker after 1.5s of quiet
            if (!this.activeSpeakerResetTimer) {
              this.activeSpeakerResetTimer = setTimeout(() => {
                this.activeSpeakerId.set(null);
                this.activeSpeakerResetTimer = null;
              }, 1500);
            }
          }
        } else {
          this.localAudioLevel.set(0);
        }

        this.audioAnimFrame = requestAnimationFrame(checkVolume);
      };

      checkVolume();
    } catch (e) {
      console.warn('Audio analysis setup notice:', e);
    }
  }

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

    const audioCtx = new (window.AudioContext || (window as any).webkitAudioContext)();
    const dest = audioCtx.createMediaStreamDestination();
    const osc = audioCtx.createOscillator();
    const gain = audioCtx.createGain();
    gain.gain.value = 0.001;
    osc.connect(gain);
    gain.connect(dest);
    osc.start();

    const mixed = new MediaStream();
    videoStream.getVideoTracks().forEach(t => mixed.addTrack(t));
    dest.stream.getAudioTracks().forEach(t => mixed.addTrack(t));
    return mixed;
  }

  /**
   * Set Virtual Background Blur ('none' | 'blur' | 'heavy')
   */
  setBackgroundBlur(mode: 'none' | 'blur' | 'heavy'): void {
    this.mediaEffects.applyBackgroundBlur(mode, this.rawMediaStream, (stream, videoTrack) => {
      this.localStream.set(stream);
      this.replaceLocalVideoTrack(videoTrack);
    });
  }

  private replaceLocalVideoTrack(newTrack: MediaStreamTrack): void {
    if (!this.pc) return;
    const senders = this.pc.getSenders();
    const videoSender = senders.find(s => s.track && s.track.kind === 'video');
    if (videoSender) {
      videoSender.replaceTrack(newTrack);
    }
  }

  /**
   * Join a room via WebSocket and negotiate WebRTC PeerConnection with Pion SFU
   */
  async joinRoom(roomCode: string, displayName: string, apiKey?: string, isReconnect = false, token?: string): Promise<void> {
    this.roomCode = roomCode;
    this.displayName = displayName;
    this.currentRoomCode = roomCode;
    this.currentDisplayName = displayName;
    this.currentApiKey = apiKey;
    this.currentToken = token;
    this.isLeaving = false;
    // Only reset reconnect counter on fresh join calls (not reconnect attempts)
    if (!isReconnect) {
      this.reconnectAttempts = 0;
    }
    this.connectionState.set('connecting');

    // Fetch dynamic ICE / TURN servers from backend
    let rtcConfig = this.defaultIceServers;
    try {
      const iceResp = await firstValueFrom(this.api.getICEServers(displayName));
      if (iceResp && iceResp.ice_servers && iceResp.ice_servers.length > 0) {
        rtcConfig = { iceServers: iceResp.ice_servers };
      }
    } catch (e) {
      console.warn('Using default STUN servers due to API fetch error:', e);
    }

    // Ensure local preview stream is acquired before creating RTCPeerConnection
    if (!this.localStream()) {
      await this.initLocalMedia(true, true);
    }

    // Clean up any lingering PeerConnection from a previous attempt
    if (this.pc && this.pc.connectionState !== 'closed') {
      try { this.pc.close(); } catch (_) {}
    }
    this.pc = null;

    // Clean up any lingering WebSocket from a previous attempt
    this.signaling.close();
    this.pendingRemoteCandidates = [];

    this.pc = new RTCPeerConnection(rtcConfig);
    this.makingOffer = false;
    this.initialHandshakeDone = false;

    // onnegotiationneeded: auto-handles renegotiation for screen share add/remove.
    // Only fires AFTER the initial handshake. Uses debounce to coalesce rapid events.
    this.pc.onnegotiationneeded = async () => {
      if (!this.pc || !this.initialHandshakeDone) return;
      if (this.makingOffer) return; // already negotiating
      // Ensure we're in stable state BEFORE starting — avoids invalid transitions
      if ((this.pc.signalingState as string) !== 'stable') return;
      try {
        this.makingOffer = true;
        const offer = await this.pc.createOffer();
        // In WebRTC, createOffer() leaves the signalingState as 'stable'.
        // Verify connection is still open and stable before setting local description.
        if (!this.pc || (this.pc.signalingState as string) !== 'stable') {
          this.makingOffer = false;
          return;
        }
        await this.pc.setLocalDescription(offer);
        this.sendWS('offer', { sdp: offer });
      } catch (e) {
        console.warn('[WebRTC] onnegotiationneeded error:', e);
        this.makingOffer = false;
      }
      // makingOffer is cleared in the 'answer' case when the SFU responds
    };

    const stream = this.localStream();
    if (stream) {
      stream.getTracks().forEach(track => {
        if (this.pc) {
          this.pc.addTrack(track, stream);
        }
      });
    }

    // Ensure audio & video transceivers exist so SDP offers/answers are complete with ICE details
    const hasAudio = this.pc.getSenders().some(s => s.track && s.track.kind === 'audio');
    const hasVideo = this.pc.getSenders().some(s => s.track && s.track.kind === 'video');
    if (!hasAudio) {
      this.pc.addTransceiver('audio', { direction: 'recvonly' });
    }
    if (!hasVideo) {
      this.pc.addTransceiver('video', { direction: 'recvonly' });
    }

    // Robust remote track assignment
    this.pc.ontrack = (event) => {
      const incomingTrack = event.track;
      console.log('[WebRTC] Received remote track:', incomingTrack.kind, incomingTrack.id, event.streams);
      const incomingStream = event.streams[0] || new MediaStream([incomingTrack]);

      // Cache received stream for fast lookup by stream ID
      if (incomingStream.id) {
        this.receivedRemoteStreams.set(incomingStream.id, incomingStream);
      }

      // 1. Check if this stream ID is a remote screen share (either known ID or ending with -screen)
      if (incomingTrack.kind === 'video') {
        let screenPeerId: string | null = null;
        if (incomingStream.id.endsWith('-screen')) {
          screenPeerId = incomingStream.id.replace(/-screen$/, '');
        } else {
          for (const [peerId, screenStreamId] of this.peerScreenStreamIds.entries()) {
            if (incomingStream.id === screenStreamId) {
              screenPeerId = peerId;
              break;
            }
          }
        }

        if (screenPeerId) {
          console.log('[WebRTC] Attaching deterministic remote screen share stream from peer:', screenPeerId);
          const name = this.participants().find(p => p.id === screenPeerId)?.displayName || 'Participant';
          const existing = this.activeScreenShares().find(s => s.peerId === screenPeerId);
          let stream: MediaStream;
          if (existing && existing.stream.id === incomingStream.id) {
            if (!existing.stream.getTracks().some(t => t.id === incomingTrack.id)) {
              existing.stream.addTrack(incomingTrack);
            }
            stream = new MediaStream(existing.stream.getTracks());
          } else {
            stream = new MediaStream(incomingStream.getTracks());
          }
          this.addOrUpdateScreenShare(screenPeerId, name, false, stream);
          return;
        }

        // Secondary check: if a participant is flagged as screen sharing and this video stream
        // is NOT their existing camera stream, attach it as their screen share
        const sharingPeer = this.participants().find(p => p.isScreenSharing);
        if (sharingPeer) {
          const isExistingCamera = sharingPeer.stream && sharingPeer.stream.id === incomingStream.id;
          if (!isExistingCamera) {
            console.log('[WebRTC] Attaching secondary video stream as screen share from sharing peer:', sharingPeer.id);
            this.addOrUpdateScreenShare(sharingPeer.id, sharingPeer.displayName || 'Participant', false, new MediaStream(incomingStream.getTracks()));
            return;
          }
        }
      }

      this.participants.update(list => {
        // 2a. Deterministic check: does a participant's PeerID exactly match the incoming stream ID?
        const exactMatch = list.find(p => p.id === incomingStream.id);
        if (exactMatch) {
          const currentTracks = exactMatch.stream ? exactMatch.stream.getTracks() : [];
          if (!currentTracks.some(t => t.id === incomingTrack.id)) {
            const newStream = exactMatch.stream ? exactMatch.stream : new MediaStream();
            newStream.addTrack(incomingTrack);
            return list.map(item => item.id === exactMatch.id ? { ...item, stream: new MediaStream(newStream.getTracks()) } : item);
          }
          return list;
        }

        // 2b. Check if an existing participant already owns this stream instance
        const owner = list.find(p => p.stream && (p.stream.id === incomingStream.id || (event.streams[0] && p.stream.id === event.streams[0].id)));
        if (owner && owner.stream) {
          if (!owner.stream.getTracks().some(t => t.id === incomingTrack.id)) {
            owner.stream.addTrack(incomingTrack);
          }
          // Clone MediaStream with all current tracks so Angular change detection & HTMLMediaElement re-render video
          const updatedStream = new MediaStream(owner.stream.getTracks());
          return list.map(item => item.id === owner.id ? { ...item, stream: updatedStream } : item);
        }

        // 3. Match participant who already has a stream but is missing this track kind
        const participantNeedingTrack = list.find(p =>
          p.stream &&
          ((incomingTrack.kind === 'video' && p.stream.getVideoTracks().length === 0) ||
           (incomingTrack.kind === 'audio' && p.stream.getAudioTracks().length === 0))
        );
        if (participantNeedingTrack && participantNeedingTrack.stream) {
          if (!participantNeedingTrack.stream.getTracks().some(t => t.id === incomingTrack.id)) {
            participantNeedingTrack.stream.addTrack(incomingTrack);
          }
          const updatedStream = new MediaStream(participantNeedingTrack.stream.getTracks());
          return list.map(item => item.id === participantNeedingTrack.id ? { ...item, stream: updatedStream } : item);
        }

        // 4. Otherwise assign this stream to the first participant without a stream
        let assigned = false;
        return list.map(p => {
          if (!assigned && !p.stream) {
            assigned = true;
            return { ...p, stream: new MediaStream(incomingStream.getTracks()) };
          }
          return p;
        });
      });
    };

    this.pc.onicecandidate = (event) => {
      if (event.candidate) {
        this.sendWS('candidate', { candidate: event.candidate.toJSON() });
      }
    };

    // Gap #4: Monitor ICE and connection state, auto-recovering via ICE restart
    let iceDisconnectTimer: any = null;
    this.pc.oniceconnectionstatechange = async () => {
      if (!this.pc) return;
      const state = this.pc.iceConnectionState;
      console.log('[WebRTC] ICE state:', state);

      if (state === 'disconnected') {
        // Give the browser 10 seconds to self-recover before attempting ICE restart.
        // Transient disconnects (tab switch, brief network blip) usually resolve quickly.
        iceDisconnectTimer = setTimeout(async () => {
          if (!this.pc || this.pc.iceConnectionState !== 'disconnected') return;
          if (this.makingOffer) {
            console.warn('[WebRTC] ICE restart deferred — offer already in progress');
            return;
          }
          console.warn('[WebRTC] ICE still disconnected after grace period. Attempting ICE restart...');
          try {
            this.makingOffer = true;
            const offer = await this.pc.createOffer({ iceRestart: true });
            await this.pc.setLocalDescription(offer);
            this.sendWS('offer', { sdp: offer });
            // makingOffer cleared when answer arrives
          } catch (e) {
            console.error('[WebRTC] ICE restart offer error:', e);
            this.makingOffer = false;
          }
        }, 10000);
      } else {
        if (iceDisconnectTimer) {
          clearTimeout(iceDisconnectTimer);
          iceDisconnectTimer = null;
        }
      }

      if (state === 'failed') {
        console.warn('[WebRTC] ICE failed. Initiating automatic ICE restart...');
        if (this.makingOffer) return; // already negotiating
        try {
          this.makingOffer = true;
          const offer = await this.pc.createOffer({ iceRestart: true });
          await this.pc.setLocalDescription(offer);
          this.sendWS('offer', { sdp: offer });
          // makingOffer cleared when answer arrives
        } catch (e) {
          console.error('[WebRTC] ICE restart offer error:', e);
          this.makingOffer = false;
        }
      }
    };

    this.pc.onconnectionstatechange = () => {
      if (!this.pc) return;
      const state = this.pc.connectionState;
      console.log('[WebRTC] PeerConnection state:', state);
      if (state === 'connected') {
        this.connectionState.set('connected');
      } else if (state === 'disconnected') {
        this.connectionState.set('reconnecting');
      } else if (state === 'failed') {
        this.connectionState.set('error');
      }
    };

    const wsUrl = this.signaling.buildUrl(apiKey, token);
    this.signaling.connect(wsUrl, {
      onOpen: () => {
        this.reconnectAttempts = 0;
        this.startStatsReporting();
        this.sendWS('join', {
          room_code: roomCode,
          display_name: displayName,
          api_key: apiKey,
          token: token
        });
      },
      onMessage: (msg) => this.handleWSMessage(msg),
      onClose: () => {
        if (!this.isLeaving) {
          this.attemptReconnect();
        } else {
          this.connectionState.set('disconnected');
        }
      },
      onError: (e) => {
        console.error('[Signaling] WebSocket error:', e);
        this.connectionState.set('error');
      }
    });
  }

  private async handleWSMessage(msg: { type: string; payload: any }): Promise<void> {
    switch (msg.type) {
      case 'room_joined': {
        this.myPeerId = msg.payload.peer_id;
        this.isHost.set(msg.payload.is_host || false);
        this.connectionState.set('connected');

        const existing: Participant[] = (msg.payload.participants || []).map((p: any) => ({
          id: p.id,
          displayName: p.display_name,
          isAudioMuted: p.is_audio_muted,
          isVideoMuted: p.is_video_muted,
          isScreenSharing: p.is_screen_sharing,
          isHost: p.is_host
        }));
        this.participants.set(existing);

        // Fix #11: Chat history for late joiners
        if (msg.payload.chat_history && msg.payload.chat_history.length > 0) {
          const chats: ChatMessage[] = msg.payload.chat_history.map((c: any) => ({
            id: c.id,
            senderId: c.sender_id,
            senderName: c.sender_name,
            content: c.content,
            timestamp: c.timestamp
          }));
          this.chatMessages.set(chats);
        }

        // Fix #15: Whiteboard history for late joiners
        if (msg.payload.whiteboard_history && msg.payload.whiteboard_history.length > 0) {
          for (const stroke of msg.payload.whiteboard_history) {
            this.whiteboardStroke.set(stroke);
          }
        }

        // Fix #15: Open Poll for late joiners
        if (msg.payload.active_poll) {
          this.activePoll.set({
            id: msg.payload.active_poll.id,
            question: msg.payload.active_poll.question,
            options: msg.payload.active_poll.options || [],
            creatorId: msg.payload.active_poll.creator_id,
            hasVoted: false
          });
        }

        if (this.pc) {
          this.makingOffer = true;
          const offer = await this.pc.createOffer();
          await this.pc.setLocalDescription(offer);
          this.sendWS('offer', { sdp: offer });
        }
        break;
      }

      case 'offer': {
        if (!this.pc) break;
        const pc = this.pc;
        const state = pc.signalingState;

        // Perfect negotiation: if we already have a local offer pending, roll it back
        // so the server's offer (which takes precedence) can be applied.
        if (state === 'have-local-offer') {
          console.log('[WebRTC] Signaling glare: rolling back our local offer to accept server offer');
          try {
            // Keep makingOffer=true during rollback to suppress onnegotiationneeded
            await pc.setLocalDescription({ type: 'rollback' });
          } catch (rollbackErr) {
            console.warn('[WebRTC] Rollback failed or redundant:', rollbackErr);
            if (pc.signalingState !== 'stable') {
              this.makingOffer = false;
              break;
            }
          }
          // DO NOT clear makingOffer yet — keep it set to suppress onnegotiationneeded
          // until the full server-offer answer cycle completes.
        } else if (state !== 'stable') {
          // Any other non-stable state (e.g. have-remote-offer) — ignore this offer
          console.warn('[WebRTC] Dropping server offer in unexpected state:', state);
          break;
        }

        // Now we must be in 'stable'
        try {
          await pc.setRemoteDescription(new RTCSessionDescription(msg.payload.sdp));
        } catch (e) {
          console.warn('[WebRTC] setRemoteDescription (offer) failed:', e);
          this.makingOffer = false;
          break;
        }
        await this.drainRemoteCandidates();

        // Verify we're in have-remote-offer before creating answer
        if (pc.signalingState !== 'have-remote-offer') {
          console.warn('[WebRTC] Unexpected state after setRemoteDescription:', pc.signalingState);
          this.makingOffer = false;
          break;
        }
        try {
          const answer = await pc.createAnswer();
          await pc.setLocalDescription(answer);
          this.sendWS('answer', { sdp: answer });
        } catch (e) {
          console.warn('[WebRTC] createAnswer/setLocalDescription failed:', e);
        }
        // Answer cycle complete — onnegotiationneeded may now fire if needed
        this.makingOffer = false;
        break;
      }

      case 'answer': {
        if (this.pc) {
          // Only apply answer if we are expecting one (have-local-offer state)
          if (this.pc.signalingState !== 'have-local-offer') {
            console.warn('[WebRTC] Dropping stale answer in state:', this.pc.signalingState);
            break;
          }
          try {
            await this.pc.setRemoteDescription(new RTCSessionDescription(msg.payload.sdp));
            await this.drainRemoteCandidates();
          } catch (e) {
            console.warn('[WebRTC] setRemoteDescription (answer) failed:', e);
          }
          // Mark handshake done so onnegotiationneeded handles future renegotiations
          this.initialHandshakeDone = true;
          this.makingOffer = false;
        }
        break;
      }

      case 'candidate': {
        const cand = msg.payload.candidate;
        if (cand) {
          // Fix #10: Buffer candidates if remote description not yet set
          if (!this.pc || !this.pc.remoteDescription) {
            this.pendingRemoteCandidates.push(cand);
          } else {
            try {
              await this.pc.addIceCandidate(new RTCIceCandidate(cand));
            } catch (e) {
              console.warn('[WebRTC] Error adding ICE candidate:', e);
            }
          }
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
        this.removeScreenShare(peerId);
        // Clean up any screen stream ID mapping for this peer
        this.peerScreenStreamIds.delete(peerId);
        break;
      }

      case 'screen_share_started': {
        const { peer_id, stream_id, display_name } = msg.payload;
        if (peer_id) {
          if (stream_id) {
            console.log('[WebRTC] Remote peer', peer_id, 'will share screen via stream:', stream_id);
            this.peerScreenStreamIds.set(peer_id, stream_id);
          }
          const name = display_name || this.participants().find(p => p.id === peer_id)?.displayName || 'Participant';
          this.remoteScreenSharePeerId.set(peer_id);
          this.participants.update(list =>
            list.map(p => p.id === peer_id ? { ...p, isScreenSharing: true } : p)
          );

          // If stream already arrived, attach it immediately
          if (stream_id && this.receivedRemoteStreams.has(stream_id)) {
            const stream = this.receivedRemoteStreams.get(stream_id)!;
            this.remoteScreenStream.set(stream);
            this.addOrUpdateScreenShare(peer_id, name, false, stream);
          } else {
            // Check if any remote video receiver track is unassigned to a participant camera
            const assignedTrackIds = new Set<string>();
            this.participants().forEach(p => p.stream?.getVideoTracks().forEach(t => assignedTrackIds.add(t.id)));
            const receivers = this.pc?.getReceivers() || [];
            const unassignedVideo = receivers
              .map(r => r.track)
              .find(t => t && t.kind === 'video' && !assignedTrackIds.has(t.id));
            if (unassignedVideo) {
              const stream = new MediaStream([unassignedVideo]);
              this.remoteScreenStream.set(stream);
              this.addOrUpdateScreenShare(peer_id, name, false, stream);
            }
          }
        }
        break;
      }

      case 'screen_share_stopped': {
        const { peer_id } = msg.payload;
        if (peer_id) {
          this.peerScreenStreamIds.delete(peer_id);
          this.participants.update(list =>
            list.map(p => p.id === peer_id ? { ...p, isScreenSharing: false } : p)
          );
          this.removeScreenShare(peer_id);
        }
        break;
      }

      case 'media_state': {
        const state = msg.payload;
        this.participants.update(list =>
          list.map(p => {
            if (p.id === state.peer_id) {
              // Gap #5: clear remote screen stream when peer stops sharing
              if (!state.is_screen_sharing && p.isScreenSharing) {
                if (this.remoteScreenSharePeerId() === p.id) {
                  this.remoteScreenSharePeerId.set(null);
                  this.remoteScreenStream.set(null);
                }
              } else if (state.is_screen_sharing && !this.remoteScreenStream()) {
                this.remoteScreenSharePeerId.set(state.peer_id);
                const assignedTrackIds = new Set<string>();
                this.participants().forEach(part => part.stream?.getVideoTracks().forEach(t => assignedTrackIds.add(t.id)));
                const receivers = this.pc?.getReceivers() || [];
                const unassignedVideo = receivers
                  .map(r => r.track)
                  .find(t => t && t.kind === 'video' && !assignedTrackIds.has(t.id));
                if (unassignedVideo) {
                  this.remoteScreenStream.set(new MediaStream([unassignedVideo]));
                }
              }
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

      case 'caption': {
        const cap = msg.payload;
        this.captions.handleRemoteCaption(cap.speaker_name, cap.text, !!cap.is_final);
        if (window.parent && window.parent !== window) {
          window.parent.postMessage({
            type: 'PROLEAD_MEET_CAPTION',
            roomCode: this.roomCode,
            speakerName: cap.speaker_name,
            text: cap.text,
            isFinal: !!cap.is_final
          }, '*');
        }
        break;
      }

      case 'whiteboard': {
        const payload = msg.payload;
        if (payload.type === 'share') {
          const isSharing = payload.is_sharing ?? payload.isSharing ?? false;
          this.isWhiteboardShared.set(isSharing);
          if (isSharing) {
            this.whiteboardSharerId.set(payload.sharer_id || payload.sharerId || null);
            this.whiteboardSharerName.set(payload.sharer_name || payload.sharerName || 'Someone');
            if (payload.mode) {
              this.whiteboardCollaborationMode.set(payload.mode);
            }
          } else {
            this.whiteboardSharerId.set(null);
            this.whiteboardSharerName.set(null);
          }
        } else if (payload.type === 'mode_change') {
          if (payload.mode) {
            this.whiteboardCollaborationMode.set(payload.mode);
          }
        }
        this.whiteboardStroke.set(payload);
        break;
      }

      case 'poll_created': {
        const poll = msg.payload;
        this.activePoll.set({
          id: poll.id,
          question: poll.question,
          options: poll.options || [],
          creatorId: poll.creator_id,
          hasVoted: false
        });
        break;
      }

      case 'poll_vote': {
        const vote = msg.payload;
        this.activePoll.update(curr => {
          if (!curr || curr.id !== vote.poll_id) return curr;
          const updatedOptions = curr.options.map(opt => {
            if (opt.id === vote.option_id) {
              return { ...opt, votes: opt.votes + 1 };
            }
            return opt;
          });
          return { ...curr, options: updatedOptions };
        });
        break;
      }

      case 'host_action': {
        const action = msg.payload.action;
        if (action === 'mute_all' || action === 'mute_participant') {
          if (!this.isAudioMuted()) {
            this.toggleAudio();
          }
        } else if (action === 'kicked') {
          this.disconnectionNotice.set({
            title: 'Removed from Meeting',
            message: 'You have been removed from the meeting by the host.',
            type: 'warning'
          });
          this.leaveRoom();
        } else if (action === 'meeting_ended') {
          this.disconnectionNotice.set({
            title: 'Meeting Concluded',
            message: 'The meeting has been concluded for all participants by the host.',
            type: 'info'
          });
          this.leaveRoom();
        }
        break;
      }

      // Fix #20: handle knock decision from host
      case 'knock_decision': {
        const decision = msg.payload;
        if (!decision.approved) {
          this.disconnectionNotice.set({
            title: 'Join Request Declined',
            message: 'Your request to join this meeting was declined by the host.',
            type: 'warning'
          });
          this.leaveRoom();
        }
        break;
      }

      // Fix #20: handle incoming knock (host receives)
      case 'knock_request': {
        const knock = msg.payload;
        this.pendingKnock.set(knock);
        break;
      }

      case 'hand_raise': {
        const hr = msg.payload;
        this.participants.update(list =>
          list.map(p => p.id === hr.peer_id ? { ...p, isHandRaised: hr.raised } : p)
        );
        break;
      }

      case 'reaction': {
        const rx = msg.payload;
        this.incomingReaction.set({
          peerId: rx.peer_id,
          senderName: rx.sender_name,
          emoji: rx.emoji,
          id: Date.now() + Math.random()
        });
        this.participants.update(list =>
          list.map(p => p.id === rx.peer_id ? { ...p, reaction: rx.emoji } : p)
        );
        setTimeout(() => {
          this.participants.update(list =>
            list.map(p => p.id === rx.peer_id ? { ...p, reaction: null } : p)
          );
        }, 3000);
        break;
      }

      // Fix #6: Handle host re-assignment
      case 'host_changed': {
        const hostId = msg.payload.host_id;
        this.participants.update(list => list.map(p => ({
          ...p,
          isHost: p.id === hostId
        })));
        break;
      }

      case 'host_promoted': {
        this.isHost.set(true);
        console.log('[WebRTC] You are now the host of this meeting');
        break;
      }

      case 'watermark': {
        const payload = msg.payload;
        this.isWatermarkEnabled.set(payload.enabled);
        this.watermarkText.set(payload.text || '');
        break;
      }

      case 'breakout_create': {
        const payload = msg.payload;
        this.breakoutRooms.set(payload.rooms || []);
        break;
      }

      case 'breakout_move': {
        const payload = msg.payload;
        if (payload.peer_id === this.myPeerId) {
          const targetCode = payload.breakout_code;
          this.currentBreakoutRoom.set(targetCode);
        }
        break;
      }

      case 'breakout_end': {
        this.breakoutRooms.set([]);
        this.currentBreakoutRoom.set(null);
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
      // Gap #7: Request both video and audio so users can present system/tab sound
      const screenStream = await navigator.mediaDevices.getDisplayMedia({
        video: { cursor: 'always' } as any,
        audio: true
      });

      this.screenStream.set(screenStream);
      this.isScreenSharing.set(true);
      this.screenStreamId = screenStream.id;

      this.addOrUpdateScreenShare(this.myPeerId, (this.displayName || 'You'), true, screenStream);

      // Broadcast screen stream ID to remote peers BEFORE renegotiating so they
      // can map the incoming track's stream ID to this screen share.
      this.sendWS('screen_share_started', {
        stream_id: screenStream.id,
        peer_id: this.myPeerId,
        display_name: this.displayName
      });

      const screenTrack = screenStream.getVideoTracks()[0];
      const screenAudioTrack = screenStream.getAudioTracks()[0];

      if (this.pc) {
        this.screenTrackSender = this.pc.addTrack(screenTrack, screenStream);
        if (screenAudioTrack) {
          this.screenAudioSender = this.pc.addTrack(screenAudioTrack, screenStream);
        }
        // onnegotiationneeded fires automatically after addTrack — no manual offer needed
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

    if (this.screenStreamId) {
      this.sendWS('screen_share_stopped', {
        stream_id: this.screenStreamId,
        peer_id: this.myPeerId
      });
      this.screenStreamId = null;
    }

    if (this.pc) {
      if (this.screenTrackSender) {
        this.pc.removeTrack(this.screenTrackSender);
        this.screenTrackSender = null;
      }
      if (this.screenAudioSender) {
        this.pc.removeTrack(this.screenAudioSender);
        this.screenAudioSender = null;
      }
      // onnegotiationneeded fires automatically after removeTrack — no manual offer needed
    }

    this.isScreenSharing.set(false);
    this.removeScreenShare(this.myPeerId);
    this.broadcastMediaState();
  }

  sendChatMessage(content: string): void {
    if (!content.trim()) return;
    this.sendWS('chat_message', { content });
  }

  /**
   * Live Closed Captions (Web Speech API)
   */
  toggleCaptions(): boolean {
    return this.captions.toggleCaptions(this.displayName, (text, isFinal) => {
      this.sendWS('caption', { text, is_final: isFinal });
      if (window.parent && window.parent !== window) {
        window.parent.postMessage({
          type: 'PROLEAD_MEET_CAPTION',
          roomCode: this.roomCode,
          speakerName: this.displayName,
          text: text,
          isFinal: isFinal
        }, '*');
      }
    });
  }

  /**
   * Whiteboard Sync
   */
  sendWhiteboardEvent(payload: WhiteboardStroke): void {
    this.sendWS('whiteboard', payload);
  }

  toggleWhiteboardShare(share: boolean): void {
    this.isWhiteboardShared.set(share);
    if (share) {
      this.whiteboardSharerId.set(this.myPeerId);
      this.whiteboardSharerName.set(this.displayName);
    } else {
      this.whiteboardSharerId.set(null);
      this.whiteboardSharerName.set(null);
    }
    this.sendWS('whiteboard', {
      type: 'share',
      is_sharing: share,
      sharer_id: this.myPeerId,
      sharer_name: this.displayName,
      mode: this.whiteboardCollaborationMode()
    });
  }

  setWhiteboardCollaborationMode(mode: 'everyone' | 'presenter'): void {
    this.whiteboardCollaborationMode.set(mode);
    this.sendWS('whiteboard', {
      type: 'mode_change',
      mode
    });
  }

  /**
   * In-Call Hand Raise
   */
  sendHandRaise(raised: boolean): void {
    this.sendWS('hand_raise', { raised });
  }

  /**
   * In-Call Emoji Reactions
   */
  sendReaction(emoji: string): void {
    this.sendWS('reaction', { emoji });
  }

  /**
   * Media Device Enumeration and Dynamic Device Switching
   */
  async getAvailableMediaDevices(): Promise<{ audioInputs: MediaDeviceInfo[]; videoInputs: MediaDeviceInfo[]; audioOutputs: MediaDeviceInfo[] }> {
    try {
      const devices = await navigator.mediaDevices.enumerateDevices();
      return {
        audioInputs: devices.filter(d => d.kind === 'audioinput'),
        videoInputs: devices.filter(d => d.kind === 'videoinput'),
        audioOutputs: devices.filter(d => d.kind === 'audiooutput')
      };
    } catch (e) {
      console.warn('Error enumerating devices:', e);
      return { audioInputs: [], videoInputs: [], audioOutputs: [] };
    }
  }

  async switchCamera(deviceId: string): Promise<void> {
    try {
      const newStream = await navigator.mediaDevices.getUserMedia({
        video: { deviceId: { exact: deviceId } }
      });
      const newVideoTrack = newStream.getVideoTracks()[0];
      if (!newVideoTrack) return;

      const current = this.localStream();
      if (current) {
        const oldTrack = current.getVideoTracks()[0];
        if (oldTrack) {
          oldTrack.stop();
          current.removeTrack(oldTrack);
        }
        current.addTrack(newVideoTrack);
        this.localStream.set(new MediaStream(current.getTracks()));
      }

      if (this.pc) {
        const sender = this.pc.getSenders().find(s => s.track && s.track.kind === 'video');
        if (sender) {
          await sender.replaceTrack(newVideoTrack);
        }
      }
    } catch (err) {
      console.error('Error switching camera:', err);
    }
  }

  async switchMicrophone(deviceId: string): Promise<void> {
    try {
      const newStream = await navigator.mediaDevices.getUserMedia({
        audio: { deviceId: { exact: deviceId } }
      });
      const newAudioTrack = newStream.getAudioTracks()[0];
      if (!newAudioTrack) return;

      const current = this.localStream();
      if (current) {
        const oldTrack = current.getAudioTracks()[0];
        if (oldTrack) {
          oldTrack.stop();
          current.removeTrack(oldTrack);
        }
        current.addTrack(newAudioTrack);
        this.localStream.set(new MediaStream(current.getTracks()));
      }

      if (this.pc) {
        const sender = this.pc.getSenders().find(s => s.track && s.track.kind === 'audio');
        if (sender) {
          await sender.replaceTrack(newAudioTrack);
        }
      }
    } catch (err) {
      console.error('Error switching microphone:', err);
    }
  }

  setVirtualBackground(mode: 'none' | 'blur' | 'heavy'): void {
    this.setBackgroundBlur(mode);
  }

  /**
   * Live Polls
   */
  createPoll(question: string, options: string[]): void {
    const formattedOptions: PollOption[] = options.map((opt, idx) => ({
      id: idx + 1,
      text: opt,
      votes: 0
    }));

    this.sendWS('poll_created', {
      question,
      options: formattedOptions
    });
  }

  votePoll(pollId: string, optionId: number): void {
    this.sendWS('poll_vote', {
      poll_id: pollId,
      option_id: optionId
    });

    this.activePoll.update(curr => {
      if (!curr) return curr;
      return { ...curr, hasVoted: true, userVotedOptionId: optionId };
    });
  }

  /**
   * Host Moderation Controls
   */
  muteParticipant(targetPeerId: string): void {
    this.sendWS('host_action', { action: 'mute_participant', target_id: targetPeerId });
  }

  muteAllParticipants(): void {
    this.sendWS('host_action', { action: 'mute_all' });
  }

  kickParticipant(targetPeerId: string): void {
    this.sendWS('host_action', { action: 'kick_participant', target_id: targetPeerId });
  }

  endMeetingForAll(): void {
    this.sendWS('host_action', { action: 'end_meeting' });
    this.leaveRoom();
  }

  private broadcastMediaState(): void {
    this.sendWS('media_state', {
      is_audio_muted: this.isAudioMuted(),
      is_video_muted: this.isVideoMuted(),
      is_screen_sharing: this.isScreenSharing()
    });
  }

  private sendWS(type: string, payload: any): void {
    this.signaling.send(type, payload);
  }

  /**
   * Meeting Recording — Fix #16: build composite stream including remote participant audio.
   */
  startMeetingRecording(): boolean {
    const remoteStreams = this.participants()
      .map(p => p.stream)
      .filter((s): s is MediaStream => !!s);

    return this.recording.startRecording({
      roomCode: this.roomCode,
      screenStream: this.screenStream() || this.remoteScreenStream(),
      localStream: this.localStream(),
      remoteStreams,
      audioContext: this.audioContext,
    });
  }

  stopMeetingRecording(): void {
    this.recording.stopRecording();
  }

  // Fix #20: Host approves or denies an admission knock request
  respondToKnock(knockerId: string, approved: boolean): void {
    this.sendWS('knock_decision', {
      knocker_id: knockerId,
      approved
    });
    this.pendingKnock.set(null);
  }

  // Fix #10: Drain buffered ICE candidates after SetRemoteDescription
  private async drainRemoteCandidates(): Promise<void> {
    if (!this.pc || !this.pc.remoteDescription) return;
    for (const cand of this.pendingRemoteCandidates) {
      try {
        await this.pc.addIceCandidate(new RTCIceCandidate(cand));
      } catch (e) {
        console.warn('[WebRTC] Error draining ICE candidate:', e);
      }
    }
    this.pendingRemoteCandidates = [];
  }

  // Fix #13: Exponential backoff reconnection for WebSocket signaling
  private attemptReconnect(): void {
    if (this.isLeaving) {
      this.connectionState.set('disconnected');
      return;
    }
    if (this.reconnectAttempts >= 5) {
      console.warn('[WebRTC] Max reconnect attempts reached. Giving up.');
      this.connectionState.set('disconnected');
      return;
    }
    this.reconnectAttempts++;
    this.connectionState.set('connecting');
    const delay = Math.min(1000 * Math.pow(2, this.reconnectAttempts - 1), 16000);
    console.log(`[WebRTC] Reconnecting attempt ${this.reconnectAttempts} of 5 in ${delay}ms...`);
    setTimeout(() => {
      if (!this.isLeaving) {
        // Pass isReconnect=true so reconnectAttempts is NOT reset
        this.joinRoom(this.currentRoomCode, this.currentDisplayName, this.currentApiKey, true, this.currentToken);
      }
    }, delay);
  }

  // WebRTC Quality Telemetry Loop
  private startStatsReporting(): void {
    this.telemetry.start(
      () => this.pc,
      () => this.connectionState() === 'connected',
      (snapshot) => {
        this.sendWS('quality_stats', {
          rtt_ms: snapshot.rtt,
          packet_loss: snapshot.packetLoss,
          bitrate_kbps: snapshot.bitrate
        });
      }
    );
  }

  private stopStatsReporting(): void {
    this.telemetry.stop();
  }

  // Document Picture-in-Picture (PiP)
  async togglePictureInPicture(containerOrVideo?: HTMLElement): Promise<boolean> {
    const stream = this.remoteScreenStream() || this.participants().find(p => p.stream)?.stream || this.localStream();
    return this.mediaEffects.togglePictureInPicture(stream, this.roomCode, containerOrVideo);
  }

  // Dynamic Security Watermark Controls
  setWatermark(enabled: boolean, text?: string): void {
    this.isWatermarkEnabled.set(enabled);
    const wt = text || `${this.displayName || 'Participant'} • ${this.roomCode || 'ProLead'}`;
    this.watermarkText.set(wt);
    this.sendWS('watermark', { enabled, text: wt });
  }

  // Breakout Rooms Controls
  createBreakoutRooms(rooms: { id: string; name: string; roomCode: string }[]): void {
    this.sendWS('breakout_create', { rooms });
    this.breakoutRooms.set(rooms);
  }

  moveParticipantToBreakout(peerId: string, breakoutCode: string): void {
    this.sendWS('breakout_move', { peer_id: peerId, breakout_code: breakoutCode });
  }

  endBreakoutRooms(): void {
    this.sendWS('breakout_end', {});
    this.breakoutRooms.set([]);
    this.currentBreakoutRoom.set(null);
  }

  // Live Multi-Language Closed Caption Translation
  setCaptionLanguage(lang: string): void {
    this.captions.setCaptionLanguage(lang);
  }

  // ── Gap #8: Media Device Enumeration and Switching ────────────────────────
  async getMediaDevices(): Promise<{ audioInputs: MediaDeviceInfo[]; videoInputs: MediaDeviceInfo[]; audioOutputs: MediaDeviceInfo[] }> {
    try {
      const devices = await navigator.mediaDevices.enumerateDevices();
      return {
        audioInputs: devices.filter(d => d.kind === 'audioinput'),
        videoInputs: devices.filter(d => d.kind === 'videoinput'),
        audioOutputs: devices.filter(d => d.kind === 'audiooutput')
      };
    } catch (e) {
      console.warn('enumerateDevices error:', e);
      return { audioInputs: [], videoInputs: [], audioOutputs: [] };
    }
  }


  leaveRoom(): void {
    this.isLeaving = true;
    this.isHost.set(false);
    this.stopStatsReporting();
    this.isWatermarkEnabled.set(false);
    this.watermarkText.set('');
    this.breakoutRooms.set([]);
    this.currentBreakoutRoom.set(null);
    this.translatedCaption.set(null);
    this.pendingRemoteCandidates = [];
    this.stopMeetingRecording();
    this.captions.stop();
    this.mediaEffects.stopBlur();
    if (this.audioAnimFrame) {
      cancelAnimationFrame(this.audioAnimFrame);
      this.audioAnimFrame = null;
    }
    if (this.localStream()) {
      this.localStream()?.getTracks().forEach(t => t.stop());
      this.localStream.set(null);
    }
    if (this.screenStream()) {
      this.screenStream()?.getTracks().forEach(t => t.stop());
      this.screenStream.set(null);
    }
    // Gap #10: clear silence-decay timer
    if (this.activeSpeakerResetTimer) {
      clearTimeout(this.activeSpeakerResetTimer);
      this.activeSpeakerResetTimer = null;
    }
    // Gap #5: clear remote screen share state
    this.remoteScreenSharePeerId.set(null);
    this.remoteScreenStream.set(null);
    this.remoteStreamPeerMap.clear();
    this.peerScreenStreamIds.clear();
    this.receivedRemoteStreams.clear();
    if (this.pc) {
      this.pc.close();
      this.pc = null;
    }
    this.signaling.close();
    this.participants.set([]);
    this.chatMessages.set([]);
    this.activePoll.set(null);
    this.activeSpeakerId.set(null);
    this.connectionState.set('disconnected');
    this.isScreenSharing.set(false);
  }
}
