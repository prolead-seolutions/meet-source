import { test } from 'node:test';
import assert from 'node:assert';

test('ThemeService persistence simulation', () => {
  const store = new Map<string, string>();
  const mockStorage = {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => store.set(k, v)
  };

  // Default theme
  let currentTheme = mockStorage.getItem('prolead_theme') || 'dark';
  assert.strictEqual(currentTheme, 'dark');

  // Toggle to light
  currentTheme = currentTheme === 'dark' ? 'light' : 'dark';
  mockStorage.setItem('prolead_theme', currentTheme);
  assert.strictEqual(mockStorage.getItem('prolead_theme'), 'light');

  // Toggle back to dark
  currentTheme = currentTheme === 'dark' ? 'light' : 'dark';
  mockStorage.setItem('prolead_theme', currentTheme);
  assert.strictEqual(mockStorage.getItem('prolead_theme'), 'dark');
});

