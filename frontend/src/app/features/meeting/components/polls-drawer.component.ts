import { Component, input, output } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Poll } from '../../../core/services/webrtc.service';

@Component({
  selector: 'app-polls-drawer',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './polls-drawer.component.html',
  styleUrl: './polls-drawer.component.css'
})
export class PollsDrawerComponent {
  readonly activePoll = input<Poll | null>(null);
  readonly isHost = input<boolean>(false);

  readonly closed = output<void>();
  readonly voted = output<{ pollId: string; optionId: number }>();
  readonly created = output<{ question: string; options: string[] }>();
  readonly validationError = output<string>();

  pollQuestion = '';
  pollOptions = ['', ''];

  addOption(): void {
    if (this.pollOptions.length < 6) {
      this.pollOptions.push('');
    }
  }

  removeOption(i: number): void {
    if (this.pollOptions.length > 2) {
      this.pollOptions.splice(i, 1);
    }
  }

  submitPoll(): void {
    const q = this.pollQuestion.trim();
    const opts = this.pollOptions.map(o => o.trim()).filter(o => o.length > 0);
    if (!q || opts.length < 2) {
      this.validationError.emit('Enter a question and at least 2 options');
      return;
    }
    this.created.emit({ question: q, options: opts });
    this.pollQuestion = '';
    this.pollOptions = ['', ''];
  }

  totalVotes(poll: Poll | null): number {
    if (!poll || !poll.options) return 0;
    return poll.options.reduce((sum, opt) => sum + (opt.votes || 0), 0);
  }
}
