import { Component, OnInit, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { DomSanitizer, SafeResourceUrl } from '@angular/platform-browser';
import { ProjectStateService } from '../../services/project-state.service';
import { ApiService } from '../../../../core/services/api.service';

@Component({
  selector: 'app-embed',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './embed.component.html',
  styleUrl: './embed.component.css'
})
export class EmbedComponent implements OnInit {
  readonly state = inject(ProjectStateService);
  private readonly api = inject(ApiService);
  private readonly sanitizer = inject(DomSanitizer);

  embedRoomCode = '';
  embedParticipantName = 'Guest Participant';
  embedTheme = 'dark';
  embedMuteAudio = false;
  embedMuteVideo = false;
  embedIframeWidth = '100%';
  embedIframeHeight = '650px';
  readonly embedGeneratedToken = signal<string>('');
  readonly embedSnippetType = signal<'html' | 'react'>('html');

  ngOnInit(): void {
    const rms = this.state.rooms();
    if (rms.length > 0 && !this.embedRoomCode) {
      this.embedRoomCode = rms[0].code;
    }
  }

  generateEmbedToken(): void {
    const proj = this.state.selectedProject();
    const code = this.embedRoomCode || (this.state.rooms().length > 0 ? this.state.rooms()[0].code : 'pro-demo-room');
    if (!proj) return;

    this.api.generateParticipantToken(
      proj.id,
      code,
      this.embedParticipantName || 'Embed User',
      'speaker',
      8
    ).subscribe({
      next: (res) => {
        this.embedGeneratedToken.set(res.token);
        this.state.showToast('Participant token attached to embed URL');
      },
      error: (e) => this.state.showAlert('Token Minting Failed', e.error?.error || e.message, 'error')
    });
  }

  get embedSnippet(): string {
    const origin = typeof window !== 'undefined' ? window.location.origin : 'https://meet.prolead.cloud';
    const params: string[] = [];
    if (this.embedParticipantName) {
      params.push(`name=${encodeURIComponent(this.embedParticipantName)}`);
    }
    if (this.embedTheme !== 'dark') {
      params.push(`theme=${encodeURIComponent(this.embedTheme)}`);
    }
    if (this.embedMuteAudio) {
      params.push('audio_muted=1');
    }
    if (this.embedMuteVideo) {
      params.push('video_muted=1');
    }
    if (this.embedGeneratedToken()) {
      params.push(`token=${encodeURIComponent(this.embedGeneratedToken())}`);
    }
    const query = params.length > 0 ? `?${params.join('&')}` : '';
    const code = this.embedRoomCode || (this.state.rooms().length > 0 ? this.state.rooms()[0].code : 'pro-demo-room');
    const src = `${origin}/meet/${code}${query}`;

    return `<iframe\n  src="${src}"\n  width="${this.embedIframeWidth}"\n  height="${this.embedIframeHeight}"\n  allow="camera; microphone; display-capture; fullscreen; autoplay"\n  style="border: none; border-radius: 12px; box-shadow: 0 10px 30px rgba(0,0,0,0.5);"\n></iframe>`;
  }

  get reactEmbedSnippet(): string {
    const origin = typeof window !== 'undefined' ? window.location.origin : 'https://meet.prolead.cloud';
    const params: string[] = [];
    if (this.embedParticipantName) params.push(`name=${encodeURIComponent(this.embedParticipantName)}`);
    if (this.embedTheme !== 'dark') params.push(`theme=${encodeURIComponent(this.embedTheme)}`);
    if (this.embedMuteAudio) params.push('audio_muted=1');
    if (this.embedMuteVideo) params.push('video_muted=1');
    if (this.embedGeneratedToken()) params.push(`token=${encodeURIComponent(this.embedGeneratedToken())}`);
    const query = params.length > 0 ? `?${params.join('&')}` : '';
    const code = this.embedRoomCode || (this.state.rooms().length > 0 ? this.state.rooms()[0].code : 'pro-demo-room');
    const src = `${origin}/meet/${code}${query}`;

    return `import React from 'react';\n\nexport const ProLeadMeet = () => {\n  return (\n    <iframe\n      src="${src}"\n      width="${this.embedIframeWidth}"\n      height="${this.embedIframeHeight}"\n      allow="camera; microphone; display-capture; fullscreen; autoplay"\n      style={{ border: 'none', borderRadius: '12px', width: '100%', height: '${this.embedIframeHeight}' }}\n      title="ProLead HD Video Meeting"\n    />\n  );\n};`;
  }

  get rawPreviewUrl(): string {
    const origin = typeof window !== 'undefined' ? window.location.origin : 'https://meet.prolead.cloud';
    const params: string[] = [];
    if (this.embedParticipantName) params.push(`name=${encodeURIComponent(this.embedParticipantName)}`);
    if (this.embedTheme !== 'dark') params.push(`theme=${encodeURIComponent(this.embedTheme)}`);
    if (this.embedMuteAudio) params.push('audio_muted=1');
    if (this.embedMuteVideo) params.push('video_muted=1');
    if (this.embedGeneratedToken()) params.push(`token=${encodeURIComponent(this.embedGeneratedToken())}`);
    const query = params.length > 0 ? `?${params.join('&')}` : '';
    const code = this.embedRoomCode || (this.state.rooms().length > 0 ? this.state.rooms()[0].code : 'pro-demo-room');
    return `${origin}/meet/${code}${query}`;
  }

  get safePreviewUrl(): SafeResourceUrl {
    return this.sanitizer.bypassSecurityTrustResourceUrl(this.rawPreviewUrl);
  }
}

