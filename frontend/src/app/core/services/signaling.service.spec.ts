import test from 'node:test';
import assert from 'node:assert/strict';

test('signaling URL builder appends api_key and token safely', () => {
  const buildUrl = (base: string, apiKey?: string, token?: string) => {
    const queryParams: string[] = [];
    if (apiKey) queryParams.push(`api_key=${encodeURIComponent(apiKey)}`);
    if (token) queryParams.push(`token=${encodeURIComponent(token)}`);
    if (queryParams.length === 0) return base;
    const sep = base.includes('?') ? '&' : '?';
    return `${base}${sep}${queryParams.join('&')}`;
  };

  assert.equal(buildUrl('ws://localhost:8080/ws'), 'ws://localhost:8080/ws');
  assert.equal(
    buildUrl('ws://localhost:8080/ws', 'plk_live_123', 'plt_abc.def'),
    'ws://localhost:8080/ws?api_key=plk_live_123&token=plt_abc.def'
  );
  assert.equal(
    buildUrl('ws://localhost:8080/ws?v=1', undefined, 'plt_abc.def'),
    'ws://localhost:8080/ws?v=1&token=plt_abc.def'
  );
});
