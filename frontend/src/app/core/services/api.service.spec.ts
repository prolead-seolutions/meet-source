import test from 'node:test';
import assert from 'node:assert/strict';
import { environment } from '../../../environments/environment.prod.ts';

test('environment.prod provides relative apiBaseUrl and dynamic wsBaseUrl', () => {
  assert.equal(environment.production, true);
  assert.equal(environment.apiBaseUrl, '/api/v1');

  // When window is not defined (Node environment), wsBaseUrl should return fallback
  const wsUrl = environment.wsBaseUrl;
  assert.ok(wsUrl.includes('/ws'), 'wsBaseUrl should point to /ws endpoint');
});

test('localStorage key management simulation', () => {
  const store = new Map<string, string>();
  const mockStorage = {
    getItem: (key: string) => store.get(key) || null,
    setItem: (key: string, val: string) => store.set(key, val),
    removeItem: (key: string) => store.delete(key),
  };

  // Set API Key
  mockStorage.setItem('prolead_api_key', 'plk_live_test123');
  assert.equal(mockStorage.getItem('prolead_api_key'), 'plk_live_test123');

  // Remove API Key
  mockStorage.removeItem('prolead_api_key');
  assert.equal(mockStorage.getItem('prolead_api_key'), null);
});

