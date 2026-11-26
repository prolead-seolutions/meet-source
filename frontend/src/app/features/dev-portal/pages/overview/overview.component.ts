import { Component, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { Router, RouterLink } from '@angular/router';
import { ProjectStateService } from '../../services/project-state.service';
import { ApiService } from '../../../../core/services/api.service';

@Component({
  selector: 'app-overview',
  standalone: true,
  imports: [CommonModule, RouterLink],
  templateUrl: './overview.component.html',
  styleUrl: './overview.component.css'
})
export class OverviewComponent {
  readonly state = inject(ProjectStateService);
  private readonly api = inject(ApiService);
  private readonly router = inject(Router);

  createAndJoinRoom(): void {
    const proj = this.state.selectedProject();
    if (!proj) return;

    this.api.createRoom(proj.id, 'Instant Meeting').subscribe({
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
}

