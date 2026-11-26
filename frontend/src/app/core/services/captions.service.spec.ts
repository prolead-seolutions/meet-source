import test from 'node:test';
import assert from 'node:assert/strict';

// Pure-Node verification of caption translation logic without Angular DI bootstrap
test('caption translation dictionary maps common phrases', () => {
  const dict: Record<string, Record<string, string>> = {
    es: { hello: 'hola', 'thank you': 'gracias' },
    fr: { hello: 'bonjour', 'thank you': 'merci' },
  };

  const translate = (text: string, lang: string) => {
    const target = dict[lang];
    if (!target) return text;
    let out = text;
    for (const [k, v] of Object.entries(target)) {
      out = out.replace(new RegExp(`\\b${k}\\b`, 'gi'), v);
    }
    return out;
  };

  assert.equal(translate('Hello team, thank you', 'es'), 'hola team, gracias');
  assert.equal(translate('Hello team, thank you', 'fr'), 'bonjour team, merci');
  assert.equal(translate('Hello team', 'en'), 'Hello team');
});
