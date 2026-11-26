import { Component, inject, signal, computed } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { ProjectStateService } from '../../services/project-state.service';
import { ApiService, Room } from '../../../../core/services/api.service';

@Component({
  selector: 'app-rooms',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterLink],
  templateUrl: './rooms.component.html',
  styleUrl: './rooms.component.css'
})
export class RoomsComponent {
  readonly state = inject(ProjectStateService);
  private readonly api = inject(ApiService);
  private readonly router = inject(Router);

  // Search filter
  roomSearchQuery = signal<string>('');

  // Create Room Modal
  showCreateRoomModal = signal<boolean>(false);
  newRoomTitle = '';
  newRoomCustomCode = '';

  // Quick Token Modal
  showTokenModal = signal<boolean>(false);
  tokenRoomCode = '';
  tokenParticipantName = 'Client User';
  tokenRole = 'speaker';
  tokenTTLHours = 2;
  generatedParticipantToken = signal<string | null>(null);

  readonly filteredRooms = computed(() => {
    const q = this.roomSearchQuery().toLowerCase().trim();
    const all = this.state.rooms();
    if (!q) return all;
    return all.filter(r => r.code.toLowerCase().includes(q) || r.title.toLowerCase().includes(q));
  });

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

  closeRoom(code: string): void {
    this.state.showConfirm(
      'Close Meeting Room',
      `Are you sure you want to close room "${code}"? Any active video participants will be disconnected immediately.`,
      () => {
        this.api.closeRoom(code).subscribe({
          next: () => {
            this.state.rooms.update(list => list.filter(r => r.code !== code));
            this.state.showToast(`Room ${code} closed`);
          },
          error: (err) => this.state.showAlert('Close Room Failed', err.error?.error || err.message, 'error')
        });
      },
      'Close Room',
      'Cancel',
      'error'
    );
  }

  copyRoomInviteLink(code: string): void {
    const origin = typeof window !== 'undefined' ? window.location.origin : '';
    const fullUrl = `${origin}/meet/${code}`;
    this.state.copyToClipboard(fullUrl, `Invite link copied: ${fullUrl}`);
  }

  openTokenModal(roomCode: string): void {
    this.tokenRoomCode = roomCode;
    this.generatedParticipantToken.set(null);
    this.showTokenModal.set(true);
  }

  generateParticipantToken(): void {
    const proj = this.state.selectedProject();
    if (!proj) return;

    this.api.generateParticipantToken(
      proj.id,
      this.tokenRoomCode,
      this.tokenParticipantName,
      this.tokenRole,
      this.tokenTTLHours
    ).subscribe({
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

