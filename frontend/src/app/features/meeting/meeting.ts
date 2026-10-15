import { 
  Component, OnInit, OnDestroy, inject, signal, computed, ElementRef, ViewChild, AfterViewInit 
} from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { WebRTCService, Participant, ChatMessage } from '../../core/services/webrtc.service';

@Component({
  selector: 'app-meeting',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './meeting.html',
  styleUrl: './meeting.css'
})
export class MeetingComponent implements OnInit, AfterViewInit, OnDestroy {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  readonly webrtc = inject(WebRTCService);

  @ViewChild('localVideo') localVideoRef!: ElementRef<HTMLVideoElement>;
  @ViewChild('screenVideo') screenVideoRef!: ElementRef<HTMLVideoElement>;
  @ViewChild('chatBottom') chatBottomRef!: ElementRef<HTMLDivElement>;

  roomCode = signal<string>('');
  displayName = signal<string>('Participant');
  currentTime = signal<string>('');
  
  // Drawer toggles
  activeDrawer = signal<'none' | 'chat' | 'people'>('none');
  isHandRaised = signal<boolean>(false);
  
  // Chat input
  chatInput = '';
  
  // Toast
  toastMessage = signal<string | null>(null);

  // Time interval
  private timer: any;

  // Track counts
  readonly totalParticipantsCount = computed(() => {
    return this.webrtc.participants().length + 1; // Remote + Self
  });

  ngOnInit(): void {
    const code = this.route.snapshot.paramMap.get('code') || '';
    const name = this.route.snapshot.queryParamMap.get('name') || 'Participant';
    
    this.roomCode.set(code);
    this.displayName.set(name);

    this.updateClock();
    this.timer = setInterval(() => this.updateClock(), 1000);

    // Join WebRTC room
    this.webrtc.joinRoom(code, name);
  }

  async ngAfterViewInit(): Promise<void> {
    // Attach local stream to local video element
    const stream = this.webrtc.localStream();
    if (stream && this.localVideoRef?.nativeElement) {
      this.localVideoRef.nativeElement.srcObject = stream;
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
    if (this.isHandRaised()) {
      this.showToast('You raised your hand');
    }
  }

  toggleDrawer(drawer: 'chat' | 'people'): void {
    if (this.activeDrawer() === drawer) {
      this.activeDrawer.set('none');
    } else {
      this.activeDrawer.set(drawer);
      if (drawer === 'chat') {
        setTimeout(() => this.scrollChatToBottom(), 100);
      }
    }
  }

  sendChatMessage(): void {
    if (!this.chatInput.trim()) return;
    this.webrtc.sendChatMessage(this.chatInput.trim());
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

  async togglePiP(videoEl: HTMLVideoElement): Promise<void> {
    try {
      if (document.pictureInPictureElement) {
        await document.exitPictureInPicture();
      } else if (videoEl && videoEl.srcObject) {
        await videoEl.requestPictureInPicture();
      }
    } catch (e) {
      console.warn('PiP notice:', e);
    }
  }

  leaveCall(): void {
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

  ngOnDestroy(): void {
    if (this.timer) {
      clearInterval(this.timer);
    }
    this.webrtc.leaveRoom();
  }
}
