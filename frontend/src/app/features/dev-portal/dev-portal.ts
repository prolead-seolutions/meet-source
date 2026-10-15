import { Component, OnInit, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { ApiService, Project, APIKey, Room } from '../../core/services/api.service';

@Component({
  selector: 'app-dev-portal',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterLink],
  templateUrl: './dev-portal.html',
  styleUrl: './dev-portal.css'
})
export class DevPortalComponent implements OnInit {
  private readonly api = inject(ApiService);
  private readonly router = inject(Router);

  readonly projects = signal<Project[]>([]);
  readonly selectedProject = signal<Project | null>(null);
  readonly apiKeys = signal<APIKey[]>([]);
  readonly rooms = signal<Room[]>([]);
  readonly isLoading = signal<boolean>(true);

  // New Project Form Modal
  showNewProjectModal = signal<boolean>(false);
  newProjectName = '';
  newProjectOrg = '';
  newProjectWebhook = '';

  // New API Key Modal
  showNewKeyModal = signal<boolean>(false);
  newKeyName = '';
  newKeyRole = 'admin';
  revealedRawKey = signal<string | null>(null);

  // Quick Join Room Code
  directRoomCode = '';

  // Toast notification
  toastMessage = signal<string | null>(null);

  ngOnInit(): void {
    this.loadProjects();
  }

  loadProjects(): void {
    this.isLoading.set(true);
    this.api.getProjects().subscribe({
      next: (data) => {
        this.projects.set(data);
        if (data.length > 0 && !this.selectedProject()) {
          this.selectProject(data[0]);
        }
        this.isLoading.set(false);
      },
      error: (err) => {
        console.error('Failed to load projects', err);
        this.isLoading.set(false);
      }
    });
  }

  selectProject(proj: Project): void {
    this.selectedProject.set(proj);
    this.loadProjectDetails(proj.id);
  }

  loadProjectDetails(projectId: string): void {
    this.api.getProjectKeys(projectId).subscribe({
      next: (keys) => this.apiKeys.set(keys),
      error: (e) => console.error(e)
    });

    this.api.listRooms(projectId).subscribe({
      next: (rms) => this.rooms.set(rms),
      error: (e) => console.error(e)
    });
  }

  createProject(): void {
    if (!this.newProjectName.trim()) return;

    this.api.createProject(this.newProjectName, this.newProjectOrg, this.newProjectWebhook).subscribe({
      next: (proj) => {
        this.projects.update(list => [proj, ...list]);
        this.selectProject(proj);
        this.showNewProjectModal.set(false);
        this.newProjectName = '';
        this.newProjectOrg = '';
        this.newProjectWebhook = '';
        this.showToast('Project created successfully');
      },
      error: (err) => alert('Failed to create project: ' + err.message)
    });
  }

  generateKey(): void {
    const proj = this.selectedProject();
    if (!proj) return;

    this.api.generateKey(proj.id, this.newKeyName || 'Backend Secret Key', this.newKeyRole).subscribe({
      next: (res) => {
        this.apiKeys.update(keys => [res.api_key, ...keys]);
        this.revealedRawKey.set(res.raw_key);
        this.newKeyName = '';
      },
      error: (err) => alert('Failed to generate key: ' + err.message)
    });
  }

  revokeKey(keyId: string): void {
    if (!confirm('Are you sure you want to revoke this API key? Applications using it will lose access.')) return;
    this.api.revokeKey(keyId).subscribe({
      next: () => {
        this.apiKeys.update(keys => keys.filter(k => k.id !== keyId));
        this.showToast('API Key revoked');
      }
    });
  }

  createAndJoinRoom(): void {
    const proj = this.selectedProject();
    if (!proj) return;

    this.api.createRoom(proj.id, 'Instant Collaboration').subscribe({
      next: (room) => {
        this.rooms.update(r => [room, ...r]);
        this.router.navigate(['/meet', room.code]);
      },
      error: (err) => alert('Failed to create room: ' + err.message)
    });
  }

  joinExistingRoom(): void {
    if (!this.directRoomCode.trim()) return;
    const cleanCode = this.directRoomCode.trim().toLowerCase();
    this.router.navigate(['/meet', cleanCode]);
  }

  copyToClipboard(text: string, label = 'Copied to clipboard'): void {
    navigator.clipboard.writeText(text);
    this.showToast(label);
  }

  showToast(msg: string): void {
    this.toastMessage.set(msg);
    setTimeout(() => this.toastMessage.set(null), 3000);
  }
}
