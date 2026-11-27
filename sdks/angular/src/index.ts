import { Component, Input, Output, EventEmitter, ElementRef, OnInit, OnDestroy, ViewChild } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ProLeadFrame, ProLeadLeaveEvent, ProLeadEndedEvent, ProLeadCaptionEvent, ProLeadQualityEvent, ProLeadDataMessageEvent } from '@prolead/meet-embed';

@Component({
  selector: 'prolead-meeting',
  standalone: true,
  imports: [CommonModule],
  template: `
    <div #container [style.width]="width" [style.height]="height" [class]="className" style="position:relative;overflow:hidden"></div>
  `,
  styles: [`:host { display: block; width: 100%; height: 100%; }`]
})
export class ProLeadMeetingComponent implements OnInit, OnDestroy {
  @Input({ required: true }) roomUrl!: string;
  @Input() width: string = '100%';
  @Input() height: string = '100%';
  @Input() className: string = '';

  @Output() leave = new EventEmitter<ProLeadLeaveEvent>();
  @Output() ended = new EventEmitter<ProLeadEndedEvent>();
  @Output() caption = new EventEmitter<ProLeadCaptionEvent>();
  @Output() quality = new EventEmitter<ProLeadQualityEvent>();
  @Output() dataMessage = new EventEmitter<ProLeadDataMessageEvent>();

  @ViewChild('container', { static: true }) containerRef!: ElementRef<HTMLDivElement>;

  private frame?: ProLeadFrame;

  ngOnInit(): void {
    if (!this.roomUrl || !this.containerRef?.nativeElement) return;

    this.frame = new ProLeadFrame(this.containerRef.nativeElement, {
      roomUrl: this.roomUrl,
      width: '100%',
      height: '100%'
    });

    this.frame.on('leave', (e) => this.leave.emit(e));
    this.frame.on('ended', (e) => this.ended.emit(e));
    this.frame.on('caption', (e) => this.caption.emit(e));
    this.frame.on('quality', (e) => this.quality.emit(e));
    this.frame.on('data', (e) => this.dataMessage.emit(e));
  }

  public reload(): void {
    this.frame?.reload();
  }

  public sendDataMessage(channel: string, data: any): void {
    this.frame?.sendDataMessage(channel, data);
  }

  ngOnDestroy(): void {
    this.frame?.destroy();
  }
}
