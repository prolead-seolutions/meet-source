import test from 'node:test';
import assert from 'node:assert/strict';

test('network quality classification thresholds', () => {
  const classify = (rttMs: number, lossPct: number): 'excellent' | 'good' | 'poor' => {
    if (rttMs > 300 || lossPct > 5) return 'poor';
    if (rttMs > 150 || lossPct > 2) return 'good';
    return 'excellent';
  };

  assert.equal(classify(40, 0), 'excellent');
  assert.equal(classify(180, 1.0), 'good');
  assert.equal(classify(80, 3.0), 'good');
  assert.equal(classify(350, 0.5), 'poor');
  assert.equal(classify(60, 6.5), 'poor');
});
