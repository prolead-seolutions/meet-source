import { Injectable } from '@angular/core';

export interface NormalizedStrokeCoords {
  fromX: number;
  fromY: number;
  toX: number;
  toY: number;
  color: string;
  size: number;
}

@Injectable({
  providedIn: 'root'
})
export class WhiteboardCanvasService {
  resolveStrokeCoordinates(stroke: any, width: number, height: number): NormalizedStrokeCoords {
    const fromXRatio = stroke.prev_x ?? stroke.prevX ?? stroke.fromX ?? 0;
    const fromYRatio = stroke.prev_y ?? stroke.prevY ?? stroke.fromY ?? 0;
    const toXRatio = stroke.curr_x ?? stroke.currX ?? stroke.toX ?? 0;
    const toYRatio = stroke.curr_y ?? stroke.currY ?? stroke.toY ?? 0;
    const color = stroke.color || '#00e5ff';
    const size = stroke.width || stroke.size || 3;

    return {
      fromX: fromXRatio <= 1.0 ? fromXRatio * width : fromXRatio,
      fromY: fromYRatio <= 1.0 ? fromYRatio * height : fromYRatio,
      toX: toXRatio <= 1.0 ? toXRatio * width : toXRatio,
      toY: toYRatio <= 1.0 ? toYRatio * height : toYRatio,
      color,
      size
    };
  }
}
