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
  readonly embedSnippetType = signal<'html' | 'react' | 'angular' | 'vue' | 'flutter' | 'node' | 'python' | 'go' | 'rust'>('html');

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

  get angularEmbedSnippet(): string {
    const code = this.embedRoomCode || (this.state.rooms().length > 0 ? this.state.rooms()[0].code : 'pro-demo-room');
    return `// In your Angular Component\nimport { Component } from '@angular/core';\nimport { ProLeadMeetingComponent } from '@prolead/meet-angular';\n\n@Component({\n  selector: 'app-meeting-view',\n  standalone: true,\n  imports: [ProLeadMeetingComponent],\n  template: \`\n    <prolead-meeting\n      [roomUrl]="'${this.rawPreviewUrl}'"\n      (ended)="onEnded($event)"\n      (caption)="onCaption($event)">\n    </prolead-meeting>\n  \`\n})\nexport class MeetingViewComponent {\n  onEnded(e: any) { console.log('Meeting concluded', e); }\n  onCaption(c: any) { console.log(c.speakerName, c.text); }\n}`;
  }

  get vueEmbedSnippet(): string {
    return `<template>\n  <ProLeadMeeting\n    room-url="${this.rawPreviewUrl}"\n    @ended="handleEnded"\n    @caption="handleCaption"\n  />\n</template>\n\n<script setup>\nimport { ProLeadMeeting } from '@prolead/meet-vue';\n\nconst handleEnded = (e) => console.log('Meeting ended', e);\nconst handleCaption = (c) => console.log(c.speakerName, c.text);\n</script>`;
  }

  get flutterEmbedSnippet(): string {
    const code = this.embedRoomCode || (this.state.rooms().length > 0 ? this.state.rooms()[0].code : 'pro-demo-room');
    return `import 'package:prolead_meet_flutter/prolead_meet_flutter.dart';\n\nfinal client = ProLeadMeetClient(\n  secret: 'YOUR_SECRET',\n  projectId: '${this.state.selectedProject()?.id || 'PROJECT_ID'}',\n);\n\n// Generate scoped token\nfinal token = client.generateToken(\n  roomCode: '${code}',\n  name: '${this.embedParticipantName}',\n);\n\nfinal roomUrl = client.buildRoomUrl(roomCode: '${code}', token: token);`;
  }

  get nodeEmbedSnippet(): string {
    const code = this.embedRoomCode || (this.state.rooms().length > 0 ? this.state.rooms()[0].code : 'pro-demo-room');
    return `import { ProLeadMeetClient } from '@prolead/meet-node';\n\nconst client = new ProLeadMeetClient({\n  apiKey: 'YOUR_API_KEY',\n  secret: 'YOUR_SECRET',\n  projectId: '${this.state.selectedProject()?.id || 'PROJECT_ID'}'\n});\n\nconst token = client.generateToken({\n  roomCode: '${code}',\n  name: '${this.embedParticipantName}',\n  role: 'speaker'\n});\n\nconst url = client.buildRoomUrl('${code}', token);`;
  }

  get pythonEmbedSnippet(): string {
    const code = this.embedRoomCode || (this.state.rooms().length > 0 ? this.state.rooms()[0].code : 'pro-demo-room');
    return `from prolead_meet import ProLeadMeetClient\n\nclient = ProLeadMeetClient(\n    api_key="YOUR_API_KEY",\n    secret="YOUR_SECRET",\n    project_id="${this.state.selectedProject()?.id || 'PROJECT_ID'}"\n)\n\ntoken = client.generate_token(\n    room_code="${code}",\n    name="${this.embedParticipantName}"\n)\n\nroom_url = client.build_room_url("${code}", token)`;
  }

  get goEmbedSnippet(): string {
    const code = this.embedRoomCode || (this.state.rooms().length > 0 ? this.state.rooms()[0].code : 'pro-demo-room');
    return `import "github.com/prolead/meet-go-sdk"\n\nclient := proleadmeet.New(proleadmeet.Config{\n    APIKey:    "YOUR_API_KEY",\n    ProjectID: "${this.state.selectedProject()?.id || 'PROJECT_ID'}",\n    Secret:    "YOUR_SECRET",\n})\n\ntoken, _ := client.GenerateToken(proleadmeet.ParticipantTokenOptions{\n    RoomCode: "${code}",\n    Name:     "${this.embedParticipantName}",\n})\n\nroomURL := client.BuildRoomURL("${code}", token, nil)`;
  }

  get rustEmbedSnippet(): string {
    const code = this.embedRoomCode || (this.state.rooms().length > 0 ? this.state.rooms()[0].code : 'pro-demo-room');
    return `use prolead_meet::ProLeadMeetClient;\n\nlet client = ProLeadMeetClient::new("YOUR_SECRET")\n    .with_project_id("${this.state.selectedProject()?.id || 'PROJECT_ID'}")\n    .with_api_key("YOUR_API_KEY");\n\nlet token = client.generate_token("${code}", "${this.embedParticipantName}", "speaker", false, 7200)?;`;
  }

  get activeSnippet(): string {
    switch (this.embedSnippetType()) {
      case 'react': return this.reactEmbedSnippet;
      case 'angular': return this.angularEmbedSnippet;
      case 'vue': return this.vueEmbedSnippet;
      case 'flutter': return this.flutterEmbedSnippet;
      case 'node': return this.nodeEmbedSnippet;
      case 'python': return this.pythonEmbedSnippet;
      case 'go': return this.goEmbedSnippet;
      case 'rust': return this.rustEmbedSnippet;
      case 'html':
      default: return this.embedSnippet;
    }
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

