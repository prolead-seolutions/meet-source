import { Injectable, signal } from '@angular/core';

export interface RecordingSources {
  roomCode: string;
  screenStream: MediaStream | null;
  localStream: MediaStream | null;
  remoteStreams: MediaStream[];
  audioContext?: AudioContext | null;
}

@Injectable({
  providedIn: 'root'
})
export class RecordingService {
  readonly isRecording = signal<boolean>(false);
  readonly recordingDuration = signal<string>('00:00');

  private mediaRecorder: MediaRecorder | null = null;
  private recordedChunks: Blob[] = [];
  private recordingTimer: any = null;
  private recordingSeconds = 0;
  private recordingVideoElements: HTMLVideoElement[] = [];
  private recordingAnimFrame: number | null = null;

  startRecording(sources: RecordingSources): boolean {
    const compositeStream = this.buildCompositeRecordingStream(sources);
    if (!compositeStream) return false;

    try {
      this.recordedChunks = [];
      const options = { mimeType: 'video/webm;codecs=vp8,opus' };
      this.mediaRecorder = new MediaRecorder(
        compositeStream,
        MediaRecorder.isTypeSupported(options.mimeType) ? options : undefined
      );

      this.mediaRecorder.ondataavailable = (event) => {
        if (event.data && event.data.size > 0) {
          this.recordedChunks.push(event.data);
        }
      };

      this.mediaRecorder.onstop = () => {
        const blob = new Blob(this.recordedChunks, { type: 'video/webm' });
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.style.display = 'none';
        a.href = url;
        a.download = `ProLead-Meeting-${sources.roomCode || 'call'}-${Date.now()}.webm`;
        document.body.appendChild(a);
        a.click();
        setTimeout(() => {
          document.body.removeChild(a);
          window.URL.revokeObjectURL(url);
        }, 100);
      };

      this.mediaRecorder.start(1000);
      this.isRecording.set(true);
      this.recordingSeconds = 0;
      this.recordingTimer = setInterval(() => {
        this.recordingSeconds++;
        const mins = String(Math.floor(this.recordingSeconds / 60)).padStart(2, '0');
        const secs = String(this.recordingSeconds % 60).padStart(2, '0');
        this.recordingDuration.set(`${mins}:${secs}`);
      }, 1000);

      return true;
    } catch (e) {
      console.error('Failed to start recording:', e);
      return false;
    }
  }

  stopRecording(): void {
    if (this.mediaRecorder && this.mediaRecorder.state !== 'inactive') {
      this.mediaRecorder.stop();
    }
    this.isRecording.set(false);
    if (this.recordingTimer) {
      clearInterval(this.recordingTimer);
      this.recordingTimer = null;
    }
    if (this.recordingAnimFrame) {
      cancelAnimationFrame(this.recordingAnimFrame);
      this.recordingAnimFrame = null;
    }
    this.cleanupRecordingVideoElements();
  }

  private buildCompositeRecordingStream(sources: RecordingSources): MediaStream | null {
    const videoSources: MediaStream[] = [];
    if (sources.screenStream && sources.screenStream.getVideoTracks().length > 0) {
      videoSources.push(sources.screenStream);
    } else {
      if (sources.localStream && sources.localStream.getVideoTracks().length > 0) {
        videoSources.push(sources.localStream);
      }
      videoSources.push(...sources.remoteStreams.filter(s => s.getVideoTracks().length > 0));
    }

    if (videoSources.length === 0 && (!sources.localStream || sources.localStream.getAudioTracks().length === 0)) {
      return null;
    }

    const composite = new MediaStream();

    if (typeof document !== 'undefined') {
      const canvas = document.createElement('canvas');
      canvas.width = 1280;
      canvas.height = 720;
      const ctx = canvas.getContext('2d');

      this.cleanupRecordingVideoElements();

      const videoEls: HTMLVideoElement[] = videoSources.map(stream => {
        const v = document.createElement('video');
        v.muted = true;
        v.playsInline = true;
        v.autoplay = true;
        v.srcObject = stream;
        v.play().catch(() => {});
        return v;
      });
      this.recordingVideoElements = videoEls;

      const drawGrid = () => {
        if (!ctx || !this.isRecording()) return;

        ctx.fillStyle = '#12141a';
        ctx.fillRect(0, 0, canvas.width, canvas.height);

        const count = videoEls.length;
        if (count === 1) {
          try {
            ctx.drawImage(videoEls[0], 0, 0, canvas.width, canvas.height);
          } catch { /* skip frame */ }
        } else if (count === 2) {
          const w = canvas.width / 2;
          videoEls.forEach((v, idx) => {
            try {
              ctx.drawImage(v, idx * w, 0, w, canvas.height);
            } catch { /* skip */ }
          });
        } else if (count > 2) {
          const cols = count <= 4 ? 2 : 3;
          const rows = Math.ceil(count / cols);
          const tileW = canvas.width / cols;
          const tileH = canvas.height / rows;

          videoEls.forEach((v, idx) => {
            const col = idx % cols;
            const row = Math.floor(idx / cols);
            try {
              ctx.drawImage(v, col * tileW, row * tileH, tileW, tileH);
            } catch { /* skip */ }
          });
        }

        this.recordingAnimFrame = requestAnimationFrame(drawGrid);
      };

      this.recordingAnimFrame = requestAnimationFrame(drawGrid);

      const canvasStream = (canvas as any).captureStream ? (canvas as any).captureStream(30) : null;
      if (canvasStream && canvasStream.getVideoTracks().length > 0) {
        composite.addTrack(canvasStream.getVideoTracks()[0]);
      } else if (videoSources[0]) {
        videoSources[0].getVideoTracks().forEach(t => composite.addTrack(t));
      }
    }

    try {
      const AudioCtx = window.AudioContext || (window as any).webkitAudioContext;
      const audioCtx = sources.audioContext || new AudioCtx();
      const dest = audioCtx.createMediaStreamDestination();

      if (sources.localStream && sources.localStream.getAudioTracks().length > 0) {
        try {
          audioCtx.createMediaStreamSource(sources.localStream).connect(dest);
        } catch { /* skip */ }
      }

      sources.remoteStreams.forEach(stream => {
        if (stream.getAudioTracks().length > 0) {
          try {
            audioCtx.createMediaStreamSource(stream).connect(dest);
          } catch { /* skip */ }
        }
      });

      dest.stream.getAudioTracks().forEach(t => composite.addTrack(t));
    } catch (e) {
      console.warn('Could not mix audio tracks for composite recording:', e);
      sources.localStream?.getAudioTracks().forEach(t => composite.addTrack(t));
    }

    return composite;
  }

  private cleanupRecordingVideoElements(): void {
    if (this.recordingVideoElements.length > 0) {
      this.recordingVideoElements.forEach(v => {
        try {
          v.pause();
          v.srcObject = null;
        } catch { /* skip */ }
      });
      this.recordingVideoElements = [];
    }
  }
}
