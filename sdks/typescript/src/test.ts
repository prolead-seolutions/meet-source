import test from 'node:test';
import assert from 'node:assert';
import { ProLeadMeetClient } from './index';

test('TypeScript SDK token and webhook verification', () => {
  const client = new ProLeadMeetClient({
    secret: 'my-super-secret-key-32-bytes-long!',
    projectId: 'p-1'
  });

  const token = client.generateToken({
    roomCode: 'pro-test-ts',
    name: 'Bob',
    role: 'speaker',
    recordingAllowed: true
  });

  assert.ok(token.startsWith('plt_'));
  assert.ok(token.includes('.'));

  const roomUrl = client.buildRoomUrl('pro-test-ts', token, { watermark: '1' });
  assert.ok(roomUrl.includes('token=plt_'));
  assert.ok(roomUrl.includes('watermark=1'));

  const payload = '{"id":"evt-1","type":"room.closed"}';
  const secret = 'test-secret';
  const crypto = require('crypto');
  const validSig = 'sha256=' + crypto.createHmac('sha256', secret).update(payload).digest('hex');

  assert.strictEqual(ProLeadMeetClient.verifyWebhookSignature(payload, validSig, secret), true);
  assert.strictEqual(ProLeadMeetClient.verifyWebhookSignature(payload, 'sha256=invalid', secret), false);
});
