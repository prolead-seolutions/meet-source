import { Injectable, signal } from '@angular/core';

export interface NetworkQualitySnapshot {
  rtt: number;
  packetLoss: number;
  bitrate: number;
  quality: 'excellent' | 'good' | 'poor';
}

@Injectable({
  providedIn: 'root'
})
export class QualityTelemetryService {
  readonly networkQuality = signal<NetworkQualitySnapshot>({
    rtt: 0,
    packetLoss: 0,
    bitrate: 0,
    quality: 'excellent'
  });

  private statsInterval: any = null;

  static classifyQuality(rttMs: number, lossPct: number): 'excellent' | 'good' | 'poor' {
    if (rttMs > 300 || lossPct > 5) return 'poor';
    if (rttMs > 150 || lossPct > 2) return 'good';
    return 'excellent';
  }

  start(
    getPeerConnection: () => RTCPeerConnection | null,
    isConnected: () => boolean,
    onReport: (snapshot: NetworkQualitySnapshot) => void
  ): void {
    this.stop();
    let lastBytesSent = 0;
    let lastTimestamp = Date.now();

    this.statsInterval = setInterval(async () => {
      const pc = getPeerConnection();
      if (!pc || !isConnected()) return;

      try {
        const stats = await pc.getStats();
        let currentRtt = 0;
        let packetsLost = 0;
        let totalPackets = 0;
        let currentBytes = 0;

        stats.forEach(report => {
          if (report.type === 'candidate-pair' && report.state === 'succeeded') {
            if (typeof report.currentRoundTripTime === 'number') {
              currentRtt = Math.round(report.currentRoundTripTime * 1000);
            }
          }
          if (report.type === 'inbound-rtp' && report.kind === 'video') {
            packetsLost += report.packetsLost || 0;
            totalPackets += (report.packetsReceived || 0) + (report.packetsLost || 0);
          }
          if (report.type === 'outbound-rtp') {
            currentBytes += report.bytesSent || 0;
          }
        });

        const now = Date.now();
        const timeDiffSec = (now - lastTimestamp) / 1000;
        let bitrateKbps = 0;
        if (timeDiffSec > 0 && lastBytesSent > 0 && currentBytes >= lastBytesSent) {
          bitrateKbps = Math.round(((currentBytes - lastBytesSent) * 8) / (timeDiffSec * 1000));
        }
        lastBytesSent = currentBytes;
        lastTimestamp = now;

        const lossPct = totalPackets > 0 ? Number(((packetsLost / totalPackets) * 100).toFixed(1)) : 0;
        const quality = QualityTelemetryService.classifyQuality(currentRtt, lossPct);

        const snapshot: NetworkQualitySnapshot = {
          rtt: currentRtt,
          packetLoss: lossPct,
          bitrate: bitrateKbps,
          quality
        };
        this.networkQuality.set(snapshot);
        onReport(snapshot);

        // Emit quality event to parent container when embedded in iframe
        if (typeof window !== 'undefined' && window.parent && window.parent !== window) {
          window.parent.postMessage({
            type: 'PROLEAD_MEET_QUALITY',
            ...snapshot
          }, '*');
        }
      } catch {
        // Silently ignore transient stats errors
      }
    }, 5000);
  }

  stop(): void {
    if (this.statsInterval) {
      clearInterval(this.statsInterval);
      this.statsInterval = null;
    }
  }
}
