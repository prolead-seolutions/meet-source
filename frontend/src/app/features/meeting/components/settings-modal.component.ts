import { Component, input, output } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';

@Component({
  selector: 'app-settings-modal',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './settings-modal.component.html',
  styleUrl: './settings-modal.component.css'
})
export class SettingsModalComponent {
  readonly visible = input<boolean>(false);
  readonly cameras = input<MediaDeviceInfo[]>([]);
  readonly mics = input<MediaDeviceInfo[]>([]);
  readonly speakers = input<MediaDeviceInfo[]>([]);
  readonly selectedCameraId = input<string>('');
  readonly selectedMicId = input<string>('');
  readonly selectedSpeakerId = input<string>('');
  readonly localAudioLevel = input<number>(0);
  readonly blurMode = input<'none' | 'blur' | 'heavy'>('none');

  readonly closed = output<void>();
  readonly cameraSelected = output<string>();
  readonly micSelected = output<string>();
  readonly blurModeSelected = output<'none' | 'blur' | 'heavy'>();
}
