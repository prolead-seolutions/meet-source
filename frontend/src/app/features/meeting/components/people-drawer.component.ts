import { Component, input, output } from '@angular/core';
import { CommonModule } from '@angular/common';
import { Participant } from '../../../core/services/webrtc.service';

@Component({
  selector: 'app-people-drawer',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './people-drawer.component.html',
  styleUrl: './people-drawer.component.css'
})
export class PeopleDrawerComponent {
  readonly totalCount = input<number>(1);
  readonly displayName = input<string>('Participant');
  readonly isLocalAudioMuted = input<boolean>(false);
  readonly isHost = input<boolean>(false);
  readonly participants = input<Participant[]>([]);

  readonly closed = output<void>();
  readonly shareInvite = output<void>();
  readonly mutePeer = output<string>();
  readonly kickPeer = output<{ id: string; name: string }>();
  readonly muteAll = output<void>();
  readonly endAll = output<void>();
}
