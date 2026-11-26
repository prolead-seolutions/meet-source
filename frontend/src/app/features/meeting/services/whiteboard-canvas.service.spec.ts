import test from 'node:test';
import assert from 'node:assert/strict';

test('whiteboard stroke coordinates scale normalized ratios to canvas dimensions', () => {
  const resolve = (stroke: any, width: number, height: number) => {
    const fromXRatio = stroke.prev_x ?? stroke.prevX ?? stroke.fromX ?? 0;
    const fromYRatio = stroke.prev_y ?? stroke.prevY ?? stroke.fromY ?? 0;
    const toXRatio = stroke.curr_x ?? stroke.currX ?? stroke.toX ?? 0;
    const toYRatio = stroke.curr_y ?? stroke.currY ?? stroke.toY ?? 0;
    return {
      fromX: fromXRatio <= 1.0 ? fromXRatio * width : fromXRatio,
      fromY: fromYRatio <= 1.0 ? fromYRatio * height : fromYRatio,
      toX: toXRatio <= 1.0 ? toXRatio * width : toXRatio,
      toY: toYRatio <= 1.0 ? toYRatio * height : toYRatio,
      color: stroke.color || '#00e5ff',
      size: stroke.width || stroke.size || 3
    };
  };

  const scaled = resolve({ prev_x: 0.25, prev_y: 0.5, curr_x: 0.75, curr_y: 1.0, color: '#fff', width: 5 }, 800, 400);
  assert.deepEqual(scaled, { fromX: 200, fromY: 200, toX: 600, toY: 400, color: '#fff', size: 5 });

  const absolute = resolve({ fromX: 120, fromY: 80, toX: 240, toY: 160 }, 800, 400);
  assert.deepEqual(absolute, { fromX: 120, fromY: 80, toX: 240, toY: 160, color: '#00e5ff', size: 3 });
});
