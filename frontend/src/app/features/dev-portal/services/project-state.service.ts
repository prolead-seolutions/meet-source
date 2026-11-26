import { Injectable, inject, signal } from '@angular/core';
import { ApiService, Project, APIKey, Room } from '../../../core/services/api.service';

export interface AlertDialogData {
  title: string;
  message: string;
  type?: 'error' | 'warning' | 'info' | 'success';
  confirmMode?: boolean;
  confirmText?: string;
  cancelText?: string;
  onConfirm?: () => void;
  onCancel?: () => void;
}

@Injectable({
  providedIn: 'root'
})
export class ProjectStateService {
  readonly api = inject(ApiService);

  readonly projects = signal<Project[]>([]);
  readonly selectedProject = signal<Project | null>(null);
  readonly apiKeys = signal<APIKey[]>([]);
  readonly rooms = signal<Room[]>([]);
  readonly isLoading = signal<boolean>(true);
  readonly toastMessage = signal<string | null>(null);

  // Modern HTML Alert & Confirmation Dialog
  readonly activeDialog = signal<AlertDialogData | null>(null);

  constructor() {
    this.loadProjects();
  }

  loadProjects(): void {
    this.isLoading.set(true);
    this.api.getProjects().subscribe({
      next: (data) => {
        this.projects.set(data);
        if (data.length > 0) {
          const current = this.selectedProject();
          const match = data.find(p => p.id === current?.id);
          this.selectProject(match || data[0]);
        }
        this.isLoading.set(false);
      },
      error: (err) => {
        console.error('Failed to load projects', err);
        this.isLoading.set(false);
        if (err?.status === 401) {
          this.showToast('API key required — click "API Key" in the header to authenticate');
        }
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

  showToast(msg: string): void {
    this.toastMessage.set(msg);
    setTimeout(() => this.toastMessage.set(null), 3000);
  }

  showAlert(title: string, message: string, type: 'error' | 'warning' | 'info' | 'success' = 'error'): void {
    this.activeDialog.set({
      title,
      message,
      type,
      confirmMode: false,
      confirmText: 'Understood'
    });
  }

  showConfirm(
    title: string,
    message: string,
    onConfirm: () => void,
    confirmText = 'Confirm',
    cancelText = 'Cancel',
    type: 'warning' | 'error' = 'warning',
    onCancel?: () => void
  ): void {
    this.activeDialog.set({
      title,
      message,
      type,
      confirmMode: true,
      confirmText,
      cancelText,
      onConfirm,
      onCancel
    });
  }

  closeDialog(confirmed = false): void {
    const current = this.activeDialog();
    if (current) {
      if (confirmed && current.onConfirm) {
        current.onConfirm();
      } else if (!confirmed && current.onCancel) {
        current.onCancel();
      }
      this.activeDialog.set(null);
    }
  }

  copyToClipboard(text: string, label = 'Copied to clipboard'): void {
    if (typeof navigator !== 'undefined' && navigator.clipboard) {
      navigator.clipboard.writeText(text);
    }
    this.showToast(label);
  }

  getProjectInitials(name: string): string {
    if (!name) return 'PL';
    const words = name.trim().split(/\s+/);
    if (words.length >= 2) {
      return (words[0][0] + words[1][0]).toUpperCase();
    }
    return name.slice(0, 2).toUpperCase();
  }
}

