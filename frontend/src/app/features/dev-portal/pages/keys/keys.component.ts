import { Component, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ProjectStateService } from '../../services/project-state.service';
import { ApiService } from '../../../../core/services/api.service';

@Component({
  selector: 'app-keys',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './keys.component.html',
  styleUrl: './keys.component.css'
})
export class KeysComponent {
  readonly state = inject(ProjectStateService);
  private readonly api = inject(ApiService);

  // New API Key Modal
  showNewKeyModal = signal<boolean>(false);
  newKeyName = '';
  newKeyRole = 'admin';
  revealedRawKey = signal<string | null>(null);

  // Scoped Participant Token Modal
  showTokenModal = signal<boolean>(false);
  tokenRoomCode = '';
  tokenParticipantName = 'Client User';
  tokenRole = 'speaker';
  tokenTTLHours = 2;
  generatedParticipantToken = signal<string | null>(null);

  generateKey(): void {
    const proj = this.state.selectedProject();
    if (!proj) return;

    this.api.generateKey(proj.id, this.newKeyName || 'Backend Secret Key', this.newKeyRole).subscribe({
      next: (res) => {
        this.state.apiKeys.update(keys => [res.api_key, ...keys]);
        this.revealedRawKey.set(res.raw_key);
        if (!this.api.activeApiKey()) {
          this.api.setActiveApiKey(res.raw_key);
        }
        this.newKeyName = '';
      },
      error: (err) => this.state.showAlert('Key Generation Failed', err.error?.error || err.message, 'error')
    });
  }

  revokeKey(keyId: string): void {
    this.state.showConfirm(
      'Revoke API Key',
      'Are you sure you want to revoke this API key? Applications and backend services using it will lose access immediately.',
      () => {
        this.api.revokeKey(keyId).subscribe({
          next: () => {
            this.state.apiKeys.update(keys => keys.filter(k => k.id !== keyId));
            this.state.showToast('API Key revoked');
          },
          error: (err) => this.state.showAlert('Revocation Failed', err.error?.error || err.message, 'error')
        });
      },
      'Revoke Key',
      'Cancel',
      'error'
    );
  }

  openTokenModal(): void {
    if (this.state.rooms().length > 0) {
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
      error: (e) => this.state.showAlert('Token Minting Failed', e.error?.error || e.message, 'error')
    });
  }

  get tokenJoinUrl(): string {
    const token = this.generatedParticipantToken();
    if (!token) return '';
    const origin = typeof window !== 'undefined' ? window.location.origin : 'https://meet.prolead.cloud';
    return `${origin}/meet/${this.tokenRoomCode}?token=${encodeURIComponent(token)}`;
  }
}

