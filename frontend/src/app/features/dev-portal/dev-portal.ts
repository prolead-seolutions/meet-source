import { Component, OnInit, inject, signal, computed } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { ApiService, Project } from '../../core/services/api.service';
import { AuthService } from '../../core/services/auth.service';
import { ThemeService } from '../../core/services/theme.service';
import { ProjectStateService } from './services/project-state.service';

@Component({
  selector: 'app-dev-portal',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterLink, RouterLinkActive, RouterOutlet],
  templateUrl: './dev-portal.html',
  styleUrl: './dev-portal.css'
})
export class DevPortalComponent implements OnInit {
  readonly state = inject(ProjectStateService);
  readonly api = inject(ApiService);
  readonly auth = inject(AuthService);
  readonly themeService = inject(ThemeService);
  private readonly router = inject(Router);

  // Active API Key management
  apiKeyInput = '';
  readonly showApiKeyModal = signal<boolean>(false);

  // Direct Join Room Code
  directRoomCode = '';

  // New Project Modal
  readonly showNewProjectModal = signal<boolean>(false);
  newProjectName = '';
  newProjectOrg = '';
  newProjectWebhook = '';

  // New API Key Modal (Quick Global Access)
  readonly showNewKeyModal = signal<boolean>(false);
  newKeyName = '';
  newKeyRole = 'admin';
  readonly revealedRawKey = signal<string | null>(null);

  // Create Room Modal (Quick Global Access)
  readonly showCreateRoomModal = signal<boolean>(false);
  newRoomTitle = '';
  newRoomCustomCode = '';

  // Issue Participant Token Modal (Quick Global Access)
  readonly showTokenModal = signal<boolean>(false);
  tokenRoomCode = '';
  tokenParticipantName = 'Client User';
  tokenRole = 'speaker';
  tokenTTLHours = 2;
  readonly generatedParticipantToken = signal<string | null>(null);

  // Active key display (masked)
  readonly activeKeyDisplay = computed(() => {
    const key = this.api.activeApiKey();
    if (!key) return null;
    if (key.length <= 16) return key;
    return `${key.slice(0, 10)}••••${key.slice(-4)}`;
  });

  ngOnInit(): void {
    this.apiKeyInput = this.api.activeApiKey();
    if (this.auth.isAuthenticated() && !this.auth.currentUser()) {
      this.auth.loadMe().subscribe({ error: () => {} });
    }
  }

  logout(): void {
    this.auth.logout();
    this.router.navigate(['/login']);
  }

  saveApiKey(): void {
    this.api.setActiveApiKey(this.apiKeyInput);
    this.state.showToast('API Key saved & applied');
    this.showApiKeyModal.set(false);
    this.state.loadProjects();
  }

  clearApiKey(): void {
    this.apiKeyInput = '';
    this.api.setActiveApiKey('');
    this.state.showToast('Active API Key cleared');
    this.showApiKeyModal.set(false);
    this.state.loadProjects();
  }

  createProject(): void {
    if (!this.newProjectName.trim()) return;

    this.api.createProject(this.newProjectName, this.newProjectOrg, this.newProjectWebhook).subscribe({
      next: (proj) => {
        this.state.projects.update(list => [proj, ...list]);
        this.state.selectProject(proj);
        this.showNewProjectModal.set(false);
        this.newProjectName = '';
        this.newProjectOrg = '';
        this.newProjectWebhook = '';
        this.state.showToast('Project created successfully');
      },
      error: (err) => this.state.showAlert('Project Creation Failed', err.error?.error || err.message, 'error')
    });
  }

  generateKey(): void {
    const proj = this.state.selectedProject();
    if (!proj) return;

    this.api.generateKey(proj.id, this.newKeyName || 'Backend Secret Key', this.newKeyRole).subscribe({
      next: (res) => {
        this.state.apiKeys.update(keys => [res.api_key, ...keys]);
        this.revealedRawKey.set(res.raw_key);
        if (!this.api.activeApiKey()) {
          this.apiKeyInput = res.raw_key;
          this.api.setActiveApiKey(res.raw_key);
        }
        this.newKeyName = '';
      },
      error: (err) => this.state.showAlert('Key Generation Failed', err.error?.error || err.message, 'error')
    });
  }

  openCreateRoomModal(): void {
    this.newRoomTitle = '';
    this.newRoomCustomCode = '';
    this.showCreateRoomModal.set(true);
  }

  submitCreateRoom(): void {
    const proj = this.state.selectedProject();
    if (!proj) return;

    const title = this.newRoomTitle.trim() || 'Instant Meeting';
    const code = this.newRoomCustomCode.trim() || undefined;

    this.api.createRoom(proj.id, title, code).subscribe({
      next: (room) => {
        this.state.rooms.update(r => [room, ...r]);
        this.showCreateRoomModal.set(false);
        this.state.showToast(`Room created: ${room.code}`);
      },
      error: (err) => this.state.showAlert('Room Creation Failed', err.error?.error || err.message, 'error')
    });
  }

  createAndJoinRoom(): void {
    const proj = this.state.selectedProject();
    if (!proj) return;

    this.api.createRoom(proj.id, 'Instant Collaboration').subscribe({
      next: (room) => {
        this.state.rooms.update(r => [room, ...r]);
        const key = this.api.activeApiKey();
        const queryParams: any = {};
        if (key) queryParams.api_key = key;
        this.router.navigate(['/meet', room.code], { queryParams });
      },
      error: (err) => this.state.showAlert('Room Launch Failed', err.error?.error || err.message, 'error')
    });
  }

  joinExistingRoom(): void {
    if (!this.directRoomCode.trim()) return;
    const cleanCode = this.directRoomCode.trim().toLowerCase();
    const key = this.api.activeApiKey();
    const queryParams: any = {};
    if (key) queryParams.api_key = key;
    this.router.navigate(['/meet', cleanCode], { queryParams });
  }

  openTokenModal(roomCode?: string): void {
    if (roomCode) {
      this.tokenRoomCode = roomCode;
    } else if (this.state.rooms().length > 0) {
      this.tokenRoomCode = this.state.rooms()[0].code;
    } else {
      this.tokenRoomCode = 'pro-room';
    }
    this.generatedParticipantToken.set(null);
    this.showTokenModal.set(true);
  }

  generateParticipantToken(): void {
    const proj = this.state.selectedProject();
    if (!proj) return;

    const roomCode = this.tokenRoomCode.trim();
    const name = this.tokenParticipantName.trim() || 'Client Participant';

    this.api.generateParticipantToken(proj.id, roomCode, name, this.tokenRole, this.tokenTTLHours).subscribe({
      next: (res) => {
        this.generatedParticipantToken.set(res.token);
        this.state.showToast('Participant token minted');
      },
      error: (e) => this.state.showAlert('Token Generation Failed', e.error?.error || e.message, 'error')
    });
  }

  get tokenJoinUrl(): string {
    const token = this.generatedParticipantToken();
    if (!token) return '';
    const origin = typeof window !== 'undefined' ? window.location.origin : 'https://meet.prolead.cloud';
    return `${origin}/meet/${this.tokenRoomCode}?token=${encodeURIComponent(token)}`;
  }
}
