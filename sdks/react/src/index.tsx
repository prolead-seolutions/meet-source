import React, { useEffect, useRef } from 'react';
import { ProLeadFrame, ProLeadCaptionEvent, ProLeadLeaveEvent, ProLeadEndedEvent } from '@prolead/meet-embed';

export interface ProLeadMeetingProps {
  roomUrl: string;
  width?: string | number;
  height?: string | number;
  className?: string;
  style?: React.CSSProperties;
  onLeave?: (e: ProLeadLeaveEvent) => void;
  onEnded?: (e: ProLeadEndedEvent) => void;
  onCaption?: (e: ProLeadCaptionEvent) => void;
}

export const ProLeadMeeting: React.FC<ProLeadMeetingProps> = ({
  roomUrl,
  width = '100%',
  height = '100%',
  className,
  style,
  onLeave,
  onEnded,
  onCaption
}) => {
  const containerRef = useRef<HTMLDivElement>(null);
  const frameRef = useRef<ProLeadFrame | null>(null);

  useEffect(() => {
    if (!containerRef.current) return;

    const frame = new ProLeadFrame(containerRef.current, {
      roomUrl,
      width: '100%',
      height: '100%'
    });
    frameRef.current = frame;

    if (onLeave) frame.on('leave', onLeave);
    if (onEnded) frame.on('ended', onEnded);
    if (onCaption) frame.on('caption', onCaption);

    return () => {
      frame.destroy();
      frameRef.current = null;
    };
  }, [roomUrl]);

  return (
    <div
      ref={containerRef}
      className={className}
      style={{
        width: typeof width === 'number' ? `${width}px` : width,
        height: typeof height === 'number' ? `${height}px` : height,
        position: 'relative',
        ...style
      }}
    />
  );
};
