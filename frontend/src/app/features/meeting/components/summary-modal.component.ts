import { Component, input, output } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-summary-modal',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './summary-modal.component.html'
})
export class SummaryModalComponent {
  readonly visible = input<boolean>(false);
  readonly loading = input<boolean>(false);
  readonly summaryData = input<any>(null);
  readonly closed = output<void>();
}
