import { Component, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ProjectStateService } from '../../services/project-state.service';
import { ApiService, WebhookTestResult } from '../../../../core/services/api.service';

@Component({
  selector: 'app-webhooks',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './webhooks.component.html',
  styleUrl: './webhooks.component.css'
})
export class WebhooksComponent {
  readonly state = inject(ProjectStateService);
  private readonly api = inject(ApiService);

  readonly webhookTestLoading = signal<boolean>(false);
  readonly webhookTestResult = signal<WebhookTestResult | null>(null);

  runWebhookTest(): void {
    const proj = this.state.selectedProject();
    if (!proj) return;
    this.webhookTestLoading.set(true);
    this.webhookTestResult.set(null);

    this.api.testWebhook(proj.id).subscribe({
      next: (res) => {
        this.webhookTestResult.set(res);
        this.webhookTestLoading.set(false);
        this.state.showToast(`Webhook ping result: ${res.status}`);
      },
      error: (err) => {
        this.webhookTestResult.set({
          status: 'failed',
          duration_ms: 0,
          url: proj.webhook_url || '',
          error: err.error?.error || err.message
        });
        this.webhookTestLoading.set(false);
      }
    });
  }
}

