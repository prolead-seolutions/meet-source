import { Component, ElementRef, ViewChild, effect, input, output } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ChatMessage } from '../../../core/services/webrtc.service';

@Component({
  selector: 'app-chat-drawer',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './chat-drawer.component.html',
  styleUrl: './chat-drawer.component.css'
})
export class ChatDrawerComponent {
  readonly messages = input<ChatMessage[]>([]);
  readonly displayName = input<string>('Participant');

  readonly closed = output<void>();
  readonly messageSent = output<string>();

  @ViewChild('chatBottom') chatBottomRef?: ElementRef<HTMLDivElement>;

  draft = '';

  constructor() {
    effect(() => {
      this.messages();
      setTimeout(() => {
        this.chatBottomRef?.nativeElement?.scrollIntoView({ behavior: 'smooth' });
      }, 50);
    });
  }

  send(): void {
    const content = this.draft.trim();
    if (!content) return;
    this.messageSent.emit(content);
    this.draft = '';
  }
}
