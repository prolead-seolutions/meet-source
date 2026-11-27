import { 
  Component, OnInit, OnDestroy, inject, signal, computed, ElementRef, ViewChild, AfterViewInit, effect 
} from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { WebRTCService, Participant, ChatMessage, ActiveScreenShare } from '../../core/services/webrtc.service';
import { ApiService } from '../../core/services/api.service';
import { SummaryModalComponent } from './components/summary-modal.component';
import { SettingsModalComponent } from './components/settings-modal.component';
import { PollsDrawerComponent } from './components/polls-drawer.component';
import { ChatDrawerComponent } from './components/chat-drawer.component';
import { PeopleDrawerComponent } from './components/people-drawer.component';
import { WhiteboardCanvasService } from './services/whiteboard-canvas.service';

@Component({
  selector: 'app-meeting',
  standalone: true,
  imports: [CommonModule, FormsModule, SummaryModalComponent, SettingsModalComponent, PollsDrawerComponent, ChatDrawerComponent, PeopleDrawerComponent],
  templateUrl: './meeting.html',
  styleUrl: './meeting.css'
})
export class MeetingComponent implements OnInit, AfterViewInit, OnDestroy {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  readonly webrtc = inject(WebRTCService);
  private readonly api = inject(ApiService);
  private readonly wbCanvas = inject(WhiteboardCanvasService);

  @ViewChild('localVideo') localVideoRef!: ElementRef<HTMLVideoElement>;
  @ViewChild('screenVideo') screenVideoRef!: ElementRef<HTMLVideoElement>;
  @ViewChild('remoteScreen') remoteScreenRef!: ElementRef<HTMLVideoElement>;
  @ViewChild('chatBottom') chatBottomRef!: ElementRef<HTMLDivElement>;
  @ViewChild('whiteboardCanvas') canvasRef!: ElementRef<HTMLCanvasElement>;

  roomCode = signal<string>('');
  displayName = signal<string>('Participant');
  currentTime = signal<string>('');
  
  // Drawer toggles — Gap #11/#12: extended drawer options
  activeDrawer = signal<'none' | 'chat' | 'people' | 'whiteboard' | 'polls'>('none');
  isHandRaised = signal<boolean>(false);

  // Multi-Screen Sharing: Grid & Spotlight state
  spotlightScreenPeerId = signal<string | null>(null);
  readonly visibleScreenShares = computed(() => {
    const all = this.webrtc.activeScreenShares();
    const spotlight = this.spotlightScreenPeerId();
    if (spotlight) {
      const found = all.find(s => s.peerId === spotlight);
      return found ? [found] : all;
    }
    return all;
  });
  
  // Chat input
  chatInput = '';
  
  // Toast
  toastMessage = signal<string | null>(null);

  // Modern HTML Confirm Dialog (Zero js confirm/alert)
  readonly confirmDialog = signal<{
    title: string;
    message: string;
    confirmText?: string;
    onConfirm: () => void;
  } | null>(null);

  // Whiteboard: Resizable and Multi-Mode Layout
  whiteboardMode = signal<'drawer' | 'stage' | 'fullscreen'>('stage');
  whiteboardWidth = signal<number>(640);
  activeWbTool = signal<'pen' | 'eraser'>('pen');
  readonly wbColorPresets = ['#00e5ff', '#8b5cf6', '#10b981', '#f59e0b', '#ef4444', '#ffffff', '#1e293b'];
  isDrawing = false;
  wbColor = '#00e5ff';
  wbSize = 3;
  wbCtx: CanvasRenderingContext2D | null = null;
  wbLastX = 0;
  wbLastY = 0;

  readonly isWhiteboardActive = computed(() => {
    return this.webrtc.isWhiteboardShared() || this.activeDrawer() === 'whiteboard';
  });

  // Draggable Drawer Resize state
  private isResizingWb = false;
  private resizeStartX = 0;
  private resizeStartWidth = 640;

  // Gap #11: AI Summary
  showSummaryModal = signal<boolean>(false);
  summaryLoading = signal<boolean>(false);
  summaryData = signal<any>(null);

  // Settings & Device Selector Modal
  showSettingsModal = signal<boolean>(false);
  availableCameras = signal<MediaDeviceInfo[]>([]);
  availableMics = signal<MediaDeviceInfo[]>([]);
  availableSpeakers = signal<MediaDeviceInfo[]>([]);
  selectedCameraId = signal<string>('');
  selectedMicId = signal<string>('');
  selectedSpeakerId = signal<string>('');

  // In-call Emoji Reactions
  showReactionTray = signal<boolean>(false);
  readonly reactionEmojis = ['👍', '👏', '❤️', '😂', '🎉', '🔥'];
  floatingReactions = signal<{ id: number; emoji: string; left: number }[]>([]);

  // Time interval
  private timer: any;

  // Track counts
  readonly totalParticipantsCount = computed(() => {
    return this.webrtc.participants().length + 1; // Remote + Self
  });

  // Gap #12: Whether to show host controls in people drawer
  readonly isHost = computed(() => this.webrtc.isHost());

  // Local stroke history for replay
  private wbStrokeHistory: any[] = [];

  constructor() {
    effect(() => {
      const stroke = this.webrtc.whiteboardStroke();
      if (stroke) {
        if (stroke.type === 'clear') {
          this.wbStrokeHistory = [];
          if (this.wbCtx && this.canvasRef?.nativeElement) {
            const canvas = this.canvasRef.nativeElement;
            this.wbCtx.clearRect(0, 0, canvas.width, canvas.height);
          }
        } else if (stroke.type === 'share') {
          const isSharing = stroke.is_sharing ?? stroke.isSharing;
          if (isSharing && stroke.sharer_name && stroke.sharer_id !== this.webrtc.getMyPeerId()) {
            this.showToast(`🎨 ${stroke.sharer_name} is sharing a collaborative whiteboard!`);
            this.whiteboardMode.set('stage');
            this.activeDrawer.set('none');
            setTimeout(() => this.initWhiteboardCanvas(), 100);
          } else if (!isSharing && stroke.sharer_id !== this.webrtc.getMyPeerId()) {
            this.showToast(`Whiteboard stopped by ${stroke.sharer_name || 'presenter'}`);
            if (this.activeDrawer() === 'whiteboard') {
              this.activeDrawer.set('none');
            }
          }
        } else if (stroke.type === 'stroke' || !stroke.type) {
          this.wbStrokeHistory.push(stroke);
          if (this.wbCtx && this.canvasRef?.nativeElement) {
            this.renderNormalizedStroke(stroke);
          }
        }
      }
    });

    effect(() => {
      const rx = this.webrtc.incomingReaction();
      if (rx) {
        const item = {
          id: rx.id,
          emoji: rx.emoji,
          left: 15 + Math.random() * 70
        };
        this.floatingReactions.update(list => [...list, item]);
        setTimeout(() => {
          this.floatingReactions.update(list => list.filter(x => x.id !== item.id));
        }, 3500);
      }
    });

    effect(() => {
      const shares = this.webrtc.activeScreenShares();
      // If current spotlight peer left or stopped sharing, reset spotlight
      const spot = this.spotlightScreenPeerId();
      if (spot && !shares.some(s => s.peerId === spot)) {
        this.spotlightScreenPeerId.set(null);
      }
    });

    effect(() => {
      const isShared = this.webrtc.isWhiteboardShared();
      if (isShared) {
        setTimeout(() => this.resizeWhiteboardCanvas(), 100);
      }
    });

    effect(() => {
      const rss = this.webrtc.remoteScreenStream();
      if (rss && this.remoteScreenRef?.nativeElement) {
        this.remoteScreenRef.nativeElement.srcObject = rss;
        this.remoteScreenRef.nativeElement.play().catch(e => console.warn('[Meeting] Remote screen play note:', e));
      }
    });
  }

  // Multi-screen spotlight toggle
  toggleSpotlight(peerId: string): void {
    if (this.spotlightScreenPeerId() === peerId) {
      this.spotlightScreenPeerId.set(null);
    } else {
      this.spotlightScreenPeerId.set(peerId);
    }
  }

  onScreenShareVideoLoaded(event: Event): void {
    const video = event.target as HTMLVideoElement;
    if (video) {
      video.play().catch(err => console.warn('[Meeting] Screen share video autoplay note:', err));
    }
  }

  // Gap #5: Resolve name of remote screen sharer
  getPresenterName(): string {
    const pid = this.webrtc.remoteScreenSharePeerId();
    if (!pid) return 'Someone';
    return this.webrtc.participants().find(p => p.id === pid)?.displayName ?? 'Someone';
  }

  async ngOnInit(): Promise<void> {
    const code = this.route.snapshot.paramMap.get('code') || '';
    const name = this.route.snapshot.queryParamMap.get('name') || 'Participant';
    const apiKey = this.route.snapshot.queryParamMap.get('api_key') || localStorage.getItem('prolead_api_key') || undefined;
    const token = this.route.snapshot.queryParamMap.get('token') || undefined;
    const audioMuted = this.route.snapshot.queryParamMap.get('audio_muted') === '1';
    const videoMuted = this.route.snapshot.queryParamMap.get('video_muted') === '1';
    
    this.roomCode.set(code);
    this.displayName.set(name);

    this.updateClock();
    this.timer = setInterval(() => this.updateClock(), 1000);
    window.addEventListener('resize', this.onWindowResize);

    // Ensure local stream is ready before joining
    if (!this.webrtc.localStream()) {
      await this.webrtc.initLocalMedia(true, true);
    }

    if (audioMuted && !this.webrtc.isAudioMuted()) {
      this.webrtc.toggleAudio();
    }
    if (videoMuted && !this.webrtc.isVideoMuted()) {
      this.webrtc.toggleVideo();
    }

    // Join WebRTC room with optional API key or participant token for authentication
    await this.webrtc.joinRoom(code, name, apiKey, false, token);

    // Auto-enable dynamic security watermark if requested via URL query params or enterprise policy
    if (this.route.snapshot.queryParamMap.get('watermark') === '1') {
      this.webrtc.setWatermark(true, `${name} • ${code}`);
    }

    // Attach local stream to local video element
    const stream = this.webrtc.localStream();
    if (stream && this.localVideoRef?.nativeElement) {
      this.localVideoRef.nativeElement.srcObject = stream;
    }
  }

  ngAfterViewInit(): void {
    // Attach local stream to local video element
    const stream = this.webrtc.localStream();
    if (stream && this.localVideoRef?.nativeElement) {
      this.localVideoRef.nativeElement.srcObject = stream;
    }
  }

  onRemoteVideoLoaded(event: Event): void {
    const video = event.target as HTMLVideoElement;
    if (video) {
      video.play().catch(err => console.warn('[Meeting] Remote video autoplay note:', err));
    }
  }

  updateClock(): void {
    const now = new Date();
    this.currentTime.set(
      now.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
    );
  }

  toggleMic(): void {
    this.webrtc.toggleAudio();
  }

  toggleCam(): void {
    this.webrtc.toggleVideo();
  }

  async toggleScreenShare(): Promise<void> {
    if (this.webrtc.isScreenSharing()) {
      await this.webrtc.stopScreenShare();
    } else {
      await this.webrtc.startScreenShare();
      // Bind screen stream to stage video
      setTimeout(() => {
        const stream = this.webrtc.screenStream();
        if (stream && this.screenVideoRef?.nativeElement) {
          this.screenVideoRef.nativeElement.srcObject = stream;
        }
      }, 100);
    }
  }

  toggleHandRaise(): void {
    this.isHandRaised.update(val => !val);
    const raised = this.isHandRaised();
    this.webrtc.sendHandRaise(raised);
    if (raised) {
      this.showToast('You raised your hand ✋');
    } else {
      this.showToast('You lowered your hand');
    }
  }

  toggleReactionTray(): void {
    this.showReactionTray.update(v => !v);
  }

  triggerReaction(emoji: string): void {
    this.webrtc.sendReaction(emoji);
    this.showReactionTray.set(false);
    const item = {
      id: Date.now() + Math.random(),
      emoji,
      left: 15 + Math.random() * 70
    };
    this.floatingReactions.update(list => [...list, item]);
    setTimeout(() => {
      this.floatingReactions.update(list => list.filter(x => x.id !== item.id));
    }, 3500);
  }

  async openSettingsModal(): Promise<void> {
    const devices = await this.webrtc.getAvailableMediaDevices();
    this.availableCameras.set(devices.videoInputs);
    this.availableMics.set(devices.audioInputs);
    this.availableSpeakers.set(devices.audioOutputs);
    this.showSettingsModal.set(true);
  }

  async selectCamera(deviceId: string): Promise<void> {
    this.selectedCameraId.set(deviceId);
    await this.webrtc.switchCamera(deviceId);
  }

  async selectMicrophone(deviceId: string): Promise<void> {
    this.selectedMicId.set(deviceId);
    await this.webrtc.switchMicrophone(deviceId);
  }

  setBlurMode(mode: 'none' | 'blur' | 'heavy'): void {
    this.webrtc.setVirtualBackground(mode);
  }

  toggleDrawer(drawer: 'chat' | 'people' | 'whiteboard' | 'polls'): void {
    if (this.activeDrawer() === drawer) {
      this.activeDrawer.set('none');
    } else {
      this.activeDrawer.set(drawer);
      if (drawer === 'chat') {
        setTimeout(() => this.scrollChatToBottom(), 100);
      }
      if (drawer === 'whiteboard') {
        setTimeout(() => this.initWhiteboardCanvas(), 150);
      }
    }
  }

  sendChatMessage(content?: string): void {
    const text = (content ?? this.chatInput).trim();
    if (!text) return;
    this.webrtc.sendChatMessage(text);
    this.chatInput = '';
    setTimeout(() => this.scrollChatToBottom(), 50);
  }

  private scrollChatToBottom(): void {
    if (this.chatBottomRef?.nativeElement) {
      this.chatBottomRef.nativeElement.scrollIntoView({ behavior: 'smooth' });
    }
  }

  copyMeetingCode(): void {
    navigator.clipboard.writeText(this.roomCode());
    this.showToast('Meeting code copied');
  }

  toggleRecording(): void {
    if (this.webrtc.isRecording()) {
      this.webrtc.stopMeetingRecording();
      this.showToast('Meeting recording saved and downloaded');
    } else {
      const ok = this.webrtc.startMeetingRecording();
      if (ok) {
        this.showToast('Meeting recording started');
      } else {
        this.showToast('No active stream to record');
      }
    }
  }

  async togglePiP(videoEl?: HTMLVideoElement): Promise<void> {
    const success = await this.webrtc.togglePictureInPicture(videoEl);
    if (success) {
      this.showToast('Picture-in-Picture activated');
    }
  }

  toggleWatermark(): void {
    const nextState = !this.webrtc.isWatermarkEnabled();
    this.webrtc.setWatermark(nextState, `${this.displayName()} • ${this.roomCode()}`);
    this.showToast(nextState ? 'Dynamic security watermark enabled' : 'Watermark disabled');
  }

  leaveCall(): void {
    if (window.parent && window.parent !== window) {
      window.parent.postMessage({
        type: 'PROLEAD_MEET_LEAVE',
        roomCode: this.roomCode(),
        peerId: this.webrtc.getMyPeerId()
      }, '*');
    }
    this.webrtc.leaveRoom();
    this.router.navigate(['/']);
  }

  showToast(msg: string): void {
    this.toastMessage.set(msg);
    setTimeout(() => this.toastMessage.set(null), 3000);
  }

  attachRemoteStream(videoEl: HTMLVideoElement, stream?: MediaStream): void {
    if (videoEl && stream && videoEl.srcObject !== stream) {
      videoEl.srcObject = stream;
    }
  }

  // ── Gap #12: Host moderation controls ──────────────────────────────────────
  muteAll(): void {
    this.webrtc.muteAllParticipants();
    this.showToast('All participants muted');
  }

  kickParticipant(peerId: string, name: string): void {
    this.confirmDialog.set({
      title: 'Remove Participant',
      message: `Are you sure you want to remove ${name} from the meeting?`,
      confirmText: 'Remove Participant',
      onConfirm: () => {
        this.webrtc.kickParticipant(peerId);
        this.confirmDialog.set(null);
      }
    });
  }

  endMeetingForAll(): void {
    this.confirmDialog.set({
      title: 'End Meeting For All',
      message: 'Are you sure you want to conclude the meeting for all participants?',
      confirmText: 'End Meeting',
      onConfirm: () => {
        if (window.parent && window.parent !== window) {
          window.parent.postMessage({
            type: 'PROLEAD_MEET_ENDED',
            roomCode: this.roomCode()
          }, '*');
        }
        this.webrtc.endMeetingForAll();
        this.confirmDialog.set(null);
      }
    });
  }

  // ── Whiteboard: Collaborative & Resizable Implementation ─────────────────────
  toggleWhiteboard(): void {
    if (this.isWhiteboardActive()) {
      if (this.webrtc.isWhiteboardShared()) {
        this.webrtc.toggleWhiteboardShare(false);
      }
      if (this.activeDrawer() === 'whiteboard') {
        this.activeDrawer.set('none');
      }
      this.showToast('Whiteboard closed');
    } else {
      this.webrtc.toggleWhiteboardShare(true);
      if (this.whiteboardMode() === 'drawer') {
        this.activeDrawer.set('whiteboard');
      } else {
        this.whiteboardMode.set('stage');
        this.activeDrawer.set('none');
      }
      this.showToast('🎨 Collaborative whiteboard opened for everyone');
      setTimeout(() => this.initWhiteboardCanvas(), 80);
    }
  }

  setWhiteboardMode(mode: 'drawer' | 'stage' | 'fullscreen'): void {
    this.whiteboardMode.set(mode);
    if (mode === 'drawer') {
      this.activeDrawer.set('whiteboard');
    } else {
      if (this.activeDrawer() === 'whiteboard') {
        this.activeDrawer.set('none');
      }
    }
    if (!this.webrtc.isWhiteboardShared()) {
      this.webrtc.toggleWhiteboardShare(true);
    }
    setTimeout(() => this.resizeWhiteboardCanvas(), 60);
  }

  selectWbTool(tool: 'pen' | 'eraser'): void {
    this.activeWbTool.set(tool);
  }

  selectWbColor(color: string): void {
    this.wbColor = color;
    this.activeWbTool.set('pen');
  }

  setWbSize(size: number): void {
    this.wbSize = size;
  }

  adjustWhiteboardWidth(delta: number): void {
    const current = this.whiteboardWidth();
    const next = Math.min(Math.max(current + delta, 380), window.innerWidth - 80);
    this.whiteboardWidth.set(next);
    setTimeout(() => this.resizeWhiteboardCanvas(), 50);
  }

  resetWhiteboardWidth(): void {
    this.whiteboardWidth.set(640);
    setTimeout(() => this.resizeWhiteboardCanvas(), 50);
  }

  onResizeHandleMouseDown(e: MouseEvent): void {
    e.preventDefault();
    this.isResizingWb = true;
    this.resizeStartX = e.clientX;
    this.resizeStartWidth = this.whiteboardWidth();
    document.addEventListener('mousemove', this.onResizeMouseMove);
    document.addEventListener('mouseup', this.onResizeMouseUp);
  }

  onResizeHandleTouchStart(e: TouchEvent): void {
    if (e.touches.length === 1) {
      this.isResizingWb = true;
      this.resizeStartX = e.touches[0].clientX;
      this.resizeStartWidth = this.whiteboardWidth();
      document.addEventListener('touchmove', this.onResizeTouchMove, { passive: false });
      document.addEventListener('touchend', this.onResizeTouchEnd);
    }
  }

  private onResizeMouseMove = (e: MouseEvent) => {
    if (!this.isResizingWb) return;
    const delta = this.resizeStartX - e.clientX;
    const newWidth = Math.min(Math.max(this.resizeStartWidth + delta, 380), window.innerWidth - 100);
    this.whiteboardWidth.set(newWidth);
    this.resizeWhiteboardCanvas();
  };

  private onResizeMouseUp = () => {
    if (this.isResizingWb) {
      this.isResizingWb = false;
      document.removeEventListener('mousemove', this.onResizeMouseMove);
      document.removeEventListener('mouseup', this.onResizeMouseUp);
      this.resizeWhiteboardCanvas();
    }
  };

  private onResizeTouchMove = (e: TouchEvent) => {
    if (!this.isResizingWb || e.touches.length !== 1) return;
    e.preventDefault();
    const delta = this.resizeStartX - e.touches[0].clientX;
    const newWidth = Math.min(Math.max(this.resizeStartWidth + delta, 380), window.innerWidth - 100);
    this.whiteboardWidth.set(newWidth);
    this.resizeWhiteboardCanvas();
  };

  private onResizeTouchEnd = () => {
    if (this.isResizingWb) {
      this.isResizingWb = false;
      document.removeEventListener('touchmove', this.onResizeTouchMove);
      document.removeEventListener('touchend', this.onResizeTouchEnd);
      this.resizeWhiteboardCanvas();
    }
  };

  private onWindowResize = () => {
    this.resizeWhiteboardCanvas();
  };

  initWhiteboardCanvas(): void {
    if (!this.canvasRef?.nativeElement) return;
    const canvas = this.canvasRef.nativeElement;
    const rect = canvas.getBoundingClientRect();
    const width = Math.floor(rect.width || canvas.offsetWidth || 800);
    const height = Math.floor(rect.height || canvas.offsetHeight || 600);
    canvas.width = width;
    canvas.height = height;
    this.wbCtx = canvas.getContext('2d');
    if (this.wbCtx) {
      this.wbCtx.lineCap = 'round';
      this.wbCtx.lineJoin = 'round';
    }

    // Replay entire history onto the initialized canvas
    for (const stroke of this.wbStrokeHistory) {
      this.renderNormalizedStroke(stroke);
    }
  }

  resizeWhiteboardCanvas(): void {
    if (!this.canvasRef?.nativeElement) return;
    const canvas = this.canvasRef.nativeElement;
    const rect = canvas.getBoundingClientRect();
    const width = Math.floor(rect.width || canvas.offsetWidth || 800);
    const height = Math.floor(rect.height || canvas.offsetHeight || 600);
    if (width > 0 && height > 0 && (canvas.width !== width || canvas.height !== height)) {
      canvas.width = width;
      canvas.height = height;
      this.wbCtx = canvas.getContext('2d');
      if (this.wbCtx) {
        this.wbCtx.lineCap = 'round';
        this.wbCtx.lineJoin = 'round';
      }
      for (const stroke of this.wbStrokeHistory) {
        this.renderNormalizedStroke(stroke);
      }
    }
  }

  canDraw(): boolean {
    if (this.webrtc.whiteboardCollaborationMode() === 'everyone') return true;
    return this.webrtc.whiteboardSharerId() === this.webrtc.getMyPeerId() || !this.webrtc.whiteboardSharerId();
  }

  setWhiteboardCollaborationMode(mode: 'everyone' | 'presenter'): void {
    this.webrtc.setWhiteboardCollaborationMode(mode);
    this.showToast(mode === 'everyone' ? 'Collaboration: Anyone can now draw' : 'Collaboration: Locked to presenter only');
  }

  startDraw(e: MouseEvent): void {
    if (!this.canDraw()) {
      this.showToast('Presenter only mode: Whiteboard editing is locked');
      return;
    }
    const canvas = e.target as HTMLCanvasElement;
    if (!this.wbCtx || canvas !== this.canvasRef?.nativeElement) {
      canvas.width = Math.floor(canvas.getBoundingClientRect().width || canvas.offsetWidth || 800);
      canvas.height = Math.floor(canvas.getBoundingClientRect().height || canvas.offsetHeight || 600);
      this.wbCtx = canvas.getContext('2d');
      if (this.wbCtx) {
        this.wbCtx.lineCap = 'round';
        this.wbCtx.lineJoin = 'round';
      }
    }
    this.isDrawing = true;
    const rect = canvas.getBoundingClientRect();
    this.wbLastX = e.clientX - rect.left;
    this.wbLastY = e.clientY - rect.top;
  }

  draw(e: MouseEvent): void {
    if (!this.isDrawing || !this.wbCtx || !this.canvasRef?.nativeElement || !this.canDraw()) return;
    const canvas = this.canvasRef.nativeElement;
    const rect = canvas.getBoundingClientRect();
    const x = e.clientX - rect.left;
    const y = e.clientY - rect.top;

    const strokeColor = this.activeWbTool() === 'eraser' ? '#1a1f2e' : this.wbColor;
    const strokeSize = this.activeWbTool() === 'eraser' ? this.wbSize * 4 : this.wbSize;

    const stroke = {
      type: 'stroke',
      fromX: this.wbLastX / canvas.width,
      fromY: this.wbLastY / canvas.height,
      toX: x / canvas.width,
      toY: y / canvas.height,
      prev_x: this.wbLastX / canvas.width,
      prev_y: this.wbLastY / canvas.height,
      curr_x: x / canvas.width,
      curr_y: y / canvas.height,
      color: strokeColor,
      size: strokeSize,
      width: strokeSize
    };

    this.drawStrokeRaw(this.wbLastX, this.wbLastY, x, y, strokeColor, strokeSize);
    this.wbStrokeHistory.push(stroke);
    this.webrtc.sendWhiteboardEvent(stroke);

    this.wbLastX = x;
    this.wbLastY = y;
  }

  startDrawTouch(e: TouchEvent): void {
    if (!this.canDraw()) {
      this.showToast('Presenter only mode: Whiteboard editing is locked');
      return;
    }
    if (e.touches.length === 1) {
      e.preventDefault();
      const canvas = e.target as HTMLCanvasElement;
      if (!this.wbCtx || canvas !== this.canvasRef?.nativeElement) {
        canvas.width = Math.floor(canvas.getBoundingClientRect().width || canvas.offsetWidth || 800);
        canvas.height = Math.floor(canvas.getBoundingClientRect().height || canvas.offsetHeight || 600);
        this.wbCtx = canvas.getContext('2d');
        if (this.wbCtx) {
          this.wbCtx.lineCap = 'round';
          this.wbCtx.lineJoin = 'round';
        }
      }
      this.isDrawing = true;
      const touch = e.touches[0];
      const rect = canvas.getBoundingClientRect();
      this.wbLastX = touch.clientX - rect.left;
      this.wbLastY = touch.clientY - rect.top;
    }
  }

  drawTouch(e: TouchEvent): void {
    if (!this.isDrawing || !this.wbCtx || !this.canvasRef?.nativeElement || !this.canDraw()) return;
    if (e.touches.length === 1) {
      e.preventDefault();
      const touch = e.touches[0];
      const canvas = this.canvasRef.nativeElement;
      const rect = canvas.getBoundingClientRect();
      const x = touch.clientX - rect.left;
      const y = touch.clientY - rect.top;

      const strokeColor = this.activeWbTool() === 'eraser' ? '#1a1f2e' : this.wbColor;
      const strokeSize = this.activeWbTool() === 'eraser' ? this.wbSize * 4 : this.wbSize;

      const stroke = {
        type: 'stroke',
        fromX: this.wbLastX / canvas.width,
        fromY: this.wbLastY / canvas.height,
        toX: x / canvas.width,
        toY: y / canvas.height,
        prev_x: this.wbLastX / canvas.width,
        prev_y: this.wbLastY / canvas.height,
        curr_x: x / canvas.width,
        curr_y: y / canvas.height,
        color: strokeColor,
        size: strokeSize,
        width: strokeSize
      };

      this.drawStrokeRaw(this.wbLastX, this.wbLastY, x, y, strokeColor, strokeSize);
      this.wbStrokeHistory.push(stroke);
      this.webrtc.sendWhiteboardEvent(stroke);

      this.wbLastX = x;
      this.wbLastY = y;
    }
  }

  stopDraw(): void {
    this.isDrawing = false;
  }

  clearWhiteboard(): void {
    if (!this.wbCtx || !this.canvasRef?.nativeElement) return;
    this.confirmDialog.set({
      title: 'Clear Whiteboard',
      message: 'Are you sure you want to clear the entire whiteboard for everyone on the call?',
      confirmText: 'Clear Board',
      onConfirm: () => {
        const canvas = this.canvasRef?.nativeElement;
        if (canvas && this.wbCtx) {
          this.wbCtx.clearRect(0, 0, canvas.width, canvas.height);
          this.wbStrokeHistory = [];
          this.webrtc.sendWhiteboardEvent({ type: 'clear' });
          this.showToast('Whiteboard cleared');
        }
        this.confirmDialog.set(null);
      }
    });
  }

  exportWhiteboard(): void {
    if (!this.canvasRef?.nativeElement) return;
    const canvas = this.canvasRef.nativeElement;
    const link = document.createElement('a');
    link.download = `whiteboard-${this.roomCode()}-${Date.now()}.png`;
    link.href = canvas.toDataURL('image/png');
    link.click();
    this.showToast('Whiteboard saved as PNG');
  }

  toggleWhiteboardShare(): void {
    const nextState = !this.webrtc.isWhiteboardShared();
    this.webrtc.toggleWhiteboardShare(nextState);
    if (nextState) {
      this.showToast('Whiteboard is now live shared with everyone');
      this.whiteboardMode.set('stage');
      this.activeDrawer.set('none');
      setTimeout(() => this.resizeWhiteboardCanvas(), 60);
    } else {
      this.showToast('Stopped sharing whiteboard');
      if (this.activeDrawer() === 'whiteboard') {
        this.activeDrawer.set('none');
      }
    }
  }

  private renderNormalizedStroke(stroke: any): void {
    if (!this.wbCtx || !this.canvasRef?.nativeElement) return;
    const canvas = this.canvasRef.nativeElement;
    const { fromX, fromY, toX, toY, color, size } = this.wbCanvas.resolveStrokeCoordinates(
      stroke,
      canvas.width,
      canvas.height
    );
    this.drawStrokeRaw(fromX, fromY, toX, toY, color, size);
  }

  private drawStrokeRaw(fromX: number, fromY: number, toX: number, toY: number, color: string, size: number): void {
    if (!this.wbCtx) return;
    this.wbCtx.beginPath();
    this.wbCtx.strokeStyle = color;
    this.wbCtx.lineWidth = size;
    this.wbCtx.moveTo(fromX, fromY);
    this.wbCtx.lineTo(toX, toY);
    this.wbCtx.stroke();
  }

  // ── Gap #11: Polls ──────────────────────────────────────────────────────────
  onCreatePoll(event: { question: string; options: string[] }): void {
    this.webrtc.createPoll(event.question, event.options);
    this.showToast('Poll launched!');
    this.activeDrawer.set('none');
  }

  votePoll(pollId: string, optionId: number): void {
    this.webrtc.votePoll(pollId, optionId);
  }

  // ── Gap #11: AI Meeting Summary ─────────────────────────────────────────────
  generateSummary(): void {
    this.showSummaryModal.set(true);
    this.summaryLoading.set(true);
    this.summaryData.set(null);

    const transcripts = this.webrtc.capturedTranscripts();
    const chatMessages = this.webrtc.chatMessages().map(m => `${m.senderName}: ${m.content}`);

    this.api.generateMeetingSummary(this.roomCode(), transcripts, chatMessages).subscribe({
      next: (data) => {
        this.summaryData.set(data);
        this.summaryLoading.set(false);
      },
      error: () => {
        this.summaryData.set({ summary: 'Unable to generate summary. Try again after the meeting.' });
        this.summaryLoading.set(false);
      }
    });
  }

  closeSummaryModal(): void {
    this.showSummaryModal.set(false);
  }

  // ── Gap #11: Captions ───────────────────────────────────────────────────────
  toggleCaptions(): void {
    const on = this.webrtc.toggleCaptions();
    this.showToast(on ? 'Captions enabled' : 'Captions off');
  }

  ngOnDestroy(): void {
    if (this.timer) {
      clearInterval(this.timer);
    }
    window.removeEventListener('resize', this.onWindowResize);
    document.removeEventListener('mousemove', this.onResizeMouseMove);
    document.removeEventListener('mouseup', this.onResizeMouseUp);
    document.removeEventListener('touchmove', this.onResizeTouchMove);
    document.removeEventListener('touchend', this.onResizeTouchEnd);
    this.webrtc.leaveRoom();
  }
}
