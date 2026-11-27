import { Injectable, signal } from '@angular/core';

@Injectable({
  providedIn: 'root'
})
export class MediaEffectsService {
  readonly backgroundBlurMode = signal<'none' | 'blur' | 'heavy'>('none');
  readonly customBackgroundImage = signal<string | null>(null);
  readonly noiseGateActive = signal<boolean>(false);

  private blurCanvas: HTMLCanvasElement | null = null;
  private blurCtx: CanvasRenderingContext2D | null = null;
  private blurVideo: HTMLVideoElement | null = null;
  private blurAnimFrame: number | null = null;
  private bgImageElement: HTMLImageElement | null = null;
  private audioCtx: AudioContext | null = null;

  applyStudioVoiceClarity(
    stream: MediaStream,
    enabled: boolean
  ): MediaStream {
    this.noiseGateActive.set(enabled);
    if (!enabled || typeof window === 'undefined') {
      return stream;
    }

    try {
      const audioTrack = stream.getAudioTracks()[0];
      if (!audioTrack) return stream;

      const AudioContextClass = window.AudioContext || (window as any).webkitAudioContext;
      if (!this.audioCtx) {
        this.audioCtx = new AudioContextClass();
      }

      const source = this.audioCtx.createMediaStreamSource(stream);

      // Low-cut high-pass filter: cuts rumble and low frequency vibration below 80Hz
      const highPass = this.audioCtx.createBiquadFilter();
      highPass.type = 'highpass';
      highPass.frequency.value = 80;

      // Dynamics Compressor: acts as automatic gain leveler & speech compressor
      const compressor = this.audioCtx.createDynamicsCompressor();
      compressor.threshold.setValueAtTime(-24, this.audioCtx.currentTime);
      compressor.knee.setValueAtTime(30, this.audioCtx.currentTime);
      compressor.ratio.setValueAtTime(12, this.audioCtx.currentTime);
      compressor.attack.setValueAtTime(0.003, this.audioCtx.currentTime);
      compressor.release.setValueAtTime(0.25, this.audioCtx.currentTime);

      const destination = this.audioCtx.createMediaStreamDestination();
      source.connect(highPass);
      highPass.connect(compressor);
      compressor.connect(destination);

      const enhancedAudio = destination.stream.getAudioTracks()[0];
      return new MediaStream([enhancedAudio, ...stream.getVideoTracks()]);
    } catch {
      return stream;
    }
  }

  setVirtualBackgroundImage(imageUrl: string | null): void {
    this.customBackgroundImage.set(imageUrl);
    if (imageUrl) {
      this.bgImageElement = new Image();
      this.bgImageElement.crossOrigin = 'anonymous';
      this.bgImageElement.src = imageUrl;
    } else {
      this.bgImageElement = null;
    }
  }

  applyBackgroundBlur(
    mode: 'none' | 'blur' | 'heavy',
    rawStream: MediaStream | null,
    onStreamReady: (stream: MediaStream, videoTrack: MediaStreamTrack) => void
  ): void {
    this.backgroundBlurMode.set(mode);
    if (!rawStream) return;

    if (mode === 'none') {
      this.stopBlur();
      const rawVideoTrack = rawStream.getVideoTracks()[0];
      if (rawVideoTrack) {
        onStreamReady(rawStream, rawVideoTrack);
      }
      return;
    }

    if (!this.blurCanvas) {
      this.blurCanvas = document.createElement('canvas');
      this.blurCanvas.width = 1280;
      this.blurCanvas.height = 720;
      this.blurCtx = this.blurCanvas.getContext('2d');
      this.blurVideo = document.createElement('video');
      this.blurVideo.autoplay = true;
      this.blurVideo.muted = true;
      this.blurVideo.playsInline = true;
    }

    if (this.blurVideo) {
      this.blurVideo.srcObject = rawStream;
      this.blurVideo.play().catch(() => {});
    }

    const blurFilter = mode === 'heavy' ? 'blur(16px)' : 'blur(8px)';

    if (this.blurAnimFrame) {
      cancelAnimationFrame(this.blurAnimFrame);
      this.blurAnimFrame = null;
    }

    const renderLoop = () => {
      if (!this.blurCtx || !this.blurVideo || !this.blurCanvas) return;

      if (this.bgImageElement && this.bgImageElement.complete) {
        // Draw virtual backdrop image behind participant
        this.blurCtx.drawImage(this.bgImageElement, 0, 0, this.blurCanvas.width, this.blurCanvas.height);
      } else {
        this.blurCtx.save();
        this.blurCtx.filter = blurFilter;
        this.blurCtx.drawImage(this.blurVideo, 0, 0, this.blurCanvas.width, this.blurCanvas.height);
        this.blurCtx.restore();
      }

      // Subtle centered vignette to enhance speaker contrast
      this.blurCtx.drawImage(this.blurVideo, 160, 90, 960, 540, 160, 90, 960, 540);
      this.blurAnimFrame = requestAnimationFrame(renderLoop);
    };

    renderLoop();

    const processedVideo = this.blurCanvas.captureStream(30).getVideoTracks()[0];
    const newStream = new MediaStream([processedVideo]);
    rawStream.getAudioTracks().forEach(t => newStream.addTrack(t));
    onStreamReady(newStream, processedVideo);
  }

  stopBlur(): void {
    if (this.blurAnimFrame) {
      cancelAnimationFrame(this.blurAnimFrame);
      this.blurAnimFrame = null;
    }
  }

  async togglePictureInPicture(
    stream: MediaStream | null,
    roomCode: string,
    containerOrVideo?: HTMLElement
  ): Promise<boolean> {
    try {
      if ('documentPictureInPicture' in window) {
        const pipWindow = (window as any).documentPictureInPicture.window;
        if (pipWindow) {
          pipWindow.close();
          return false;
        }
        const pip = await (window as any).documentPictureInPicture.requestWindow({
          width: 480,
          height: 320,
        });

        Array.from(document.styleSheets).forEach((styleSheet) => {
          try {
            if (styleSheet.href) {
              const newLink = document.createElement('link');
              newLink.rel = 'stylesheet';
              newLink.type = styleSheet.type;
              newLink.media = styleSheet.media.mediaText || 'all';
              newLink.href = styleSheet.href;
              pip.document.head.appendChild(newLink);
            } else if (styleSheet.cssRules) {
              const newStyle = document.createElement('style');
              Array.from(styleSheet.cssRules).forEach((rule) => {
                newStyle.appendChild(document.createTextNode(rule.cssText));
              });
              pip.document.head.appendChild(newStyle);
            }
          } catch { /* ignore cross-origin styles */ }
        });

        const pipContainer = pip.document.createElement('div');
        pipContainer.style.background = '#0f111a';
        pipContainer.style.color = '#fff';
        pipContainer.style.height = '100vh';
        pipContainer.style.display = 'flex';
        pipContainer.style.flexDirection = 'column';
        pipContainer.style.alignItems = 'center';
        pipContainer.style.justifyContent = 'center';
        pipContainer.style.fontFamily = 'system-ui, sans-serif';
        pipContainer.style.padding = '12px';

        const miniVideo = pip.document.createElement('video');
        miniVideo.autoplay = true;
        miniVideo.playsInline = true;
        miniVideo.muted = true;
        miniVideo.style.maxWidth = '100%';
        miniVideo.style.maxHeight = '80%';
        miniVideo.style.borderRadius = '8px';
        miniVideo.style.objectFit = 'cover';

        if (stream) {
          miniVideo.srcObject = stream;
        }
        pipContainer.appendChild(miniVideo);

        const label = pip.document.createElement('div');
        label.style.marginTop = '8px';
        label.style.fontSize = '12px';
        label.style.color = '#94a3b8';
        label.textContent = `ProLead Meet • ${roomCode || 'Call'}`;
        pipContainer.appendChild(label);

        pip.document.body.style.margin = '0';
        pip.document.body.appendChild(pipContainer);
        return true;
      }

      if (document.pictureInPictureElement) {
        await document.exitPictureInPicture();
        return false;
      }
      const targetVideo = (containerOrVideo instanceof HTMLVideoElement)
        ? containerOrVideo
        : document.querySelector('video') as HTMLVideoElement;
      if (targetVideo && document.pictureInPictureEnabled) {
        await targetVideo.requestPictureInPicture();
        return true;
      }
    } catch (e) {
      console.warn('Picture-in-picture error:', e);
    }
    return false;
  }
}
