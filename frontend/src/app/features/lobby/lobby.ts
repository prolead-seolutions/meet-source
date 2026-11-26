import { Component, OnInit, OnDestroy, inject, signal, ElementRef, ViewChild, AfterViewInit } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { WebRTCService } from '../../core/services/webrtc.service';
import { ApiService } from '../../core/services/api.service';

@Component({
  selector: 'app-lobby',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterLink],
  templateUrl: './lobby.html',
  styleUrl: './lobby.css'
})
export class LobbyComponent implements OnInit, AfterViewInit, OnDestroy {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  readonly webrtc = inject(WebRTCService);
  private readonly api = inject(ApiService);

  @ViewChild('previewVideo') previewVideo!: ElementRef<HTMLVideoElement>;

  roomCode = signal<string>('');
  roomTitle = signal<string>('Meeting');
  displayName = 'Guest User';
  isJoining = signal<boolean>(false);
  isMicOn = signal<boolean>(true);
  isCamOn = signal<boolean>(true);
  toastMessage = signal<string | null>(null);

  // Gap #8: Media device signals
  videoDevices = signal<MediaDeviceInfo[]>([]);
  audioDevices = signal<MediaDeviceInfo[]>([]);
  selectedCameraId = '';
  selectedMicId = '';

  ngOnInit(): void {
    const code = this.route.snapshot.paramMap.get('code') || '';
    this.roomCode.set(code);

    const savedName = localStorage.getItem('prolead_display_name');
    if (savedName) {
      this.displayName = savedName;
    }

    // Verify or retrieve room metadata
    if (code) {
      this.api.getRoom(code).subscribe({
        next: (room) => this.roomTitle.set(room.title),
        error: () => this.roomTitle.set(`Meeting ${code}`)
      });
    }
  }

  async ngAfterViewInit(): Promise<void> {
    await this.startMediaPreview();
    const devices = await this.webrtc.getMediaDevices();
    this.videoDevices.set(devices.videoInputs);
    this.audioDevices.set(devices.audioInputs);
    if (devices.videoInputs.length > 0) this.selectedCameraId = devices.videoInputs[0].deviceId;
    if (devices.audioInputs.length > 0) this.selectedMicId = devices.audioInputs[0].deviceId;
  }

  async startMediaPreview(): Promise<void> {
    const stream = await this.webrtc.initLocalMedia(this.isCamOn(), this.isMicOn());
    if (this.previewVideo?.nativeElement) {
      this.previewVideo.nativeElement.srcObject = stream;
    }
  }

  async onCameraChange(deviceId: string): Promise<void> {
    this.selectedCameraId = deviceId;
    await this.webrtc.switchCamera(deviceId);
    if (this.previewVideo?.nativeElement) {
      this.previewVideo.nativeElement.srcObject = this.webrtc.localStream();
    }
  }

  async onMicChange(deviceId: string): Promise<void> {
    this.selectedMicId = deviceId;
    await this.webrtc.switchMicrophone(deviceId);
  }

  toggleMic(): void {
    const active = this.webrtc.toggleAudio();
    this.isMicOn.set(active);
  }

  toggleCam(): void {
    const active = this.webrtc.toggleVideo();
    this.isCamOn.set(active);
  }

  setBlur(mode: 'none' | 'blur' | 'heavy'): void {
    this.webrtc.setBackgroundBlur(mode);
    if (this.previewVideo?.nativeElement) {
      this.previewVideo.nativeElement.srcObject = this.webrtc.localStream();
    }
  }

  async joinMeeting(): Promise<void> {
    if (!this.displayName.trim()) {
      this.displayName = 'Guest User';
    }
    localStorage.setItem('prolead_display_name', this.displayName);

    this.isJoining.set(true);
    const currentApiKey = this.route.snapshot.queryParamMap.get('api_key') || localStorage.getItem('prolead_api_key') || undefined;
    const queryParams: any = { name: this.displayName };
    if (currentApiKey) {
      queryParams.api_key = currentApiKey;
    }
    // Proceed to live meeting room view
    this.router.navigate(['/room', this.roomCode()], { queryParams });
  }

  copyMeetingLink(): void {
    const url = window.location.href;
    navigator.clipboard.writeText(url);
    this.toastMessage.set('Meeting link copied to clipboard');
    setTimeout(() => this.toastMessage.set(null), 3000);
  }

  ngOnDestroy(): void {
    // Fix #21: stop camera/mic tracks if user navigates away without clicking "Join"
    if (!this.isJoining()) {
      this.webrtc.localStream()?.getTracks().forEach(t => t.stop());
      this.webrtc.localStream.set(null);
    }
  }
}
