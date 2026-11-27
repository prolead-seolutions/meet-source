import 'dart:convert';
import 'package:test/test.dart';
import 'package:crypto/crypto.dart';
import '../lib/prolead_meet_flutter.dart';

void main() {
  test('ProLeadMeetClient generates valid HMAC token and room URL', () {
    const secret = 'dart-secret-key-32-chars-long!';
    final client = ProLeadMeetClient(
      secret: secret,
      projectId: 'proj-flutter',
    );

    final token = client.generateToken(
      roomCode: 'pro-flutter-room',
      name: 'FlutterUser',
      role: 'speaker',
      recordingAllowed: true,
    );

    expect(token.startsWith('plt_'), isTrue);
    expect(token.contains('.'), isTrue);

    final roomUrl = client.buildRoomUrl(
      roomCode: 'pro-flutter-room',
      token: token,
      extraParams: {'watermark': '1'},
    );

    expect(roomUrl.contains('token=plt_'), isTrue);
    expect(roomUrl.contains('watermark=1'), isTrue);
  });

  test('ProLeadMeetClient verifies webhook signature', () {
    const secret = 'webhook-secret-dart';
    final payload = utf8.encode('{"id":"evt-dart","type":"room.closed"}');

    final hmac = Hmac(sha256, utf8.encode(secret));
    final digest = hmac.convert(payload);
    final sig = 'sha256=$digest';

    expect(
      ProLeadMeetClient.verifyWebhookSignature(
        payload: payload,
        signatureHeader: sig,
        secret: secret,
      ),
      isTrue,
    );

    expect(
      ProLeadMeetClient.verifyWebhookSignature(
        payload: payload,
        signatureHeader: 'sha256=invalid',
        secret: secret,
      ),
      isFalse,
    );
  });

  test('MediaState and SignalingMessage serialization works correctly', () {
    const state = MediaState(audio: false, video: true, screenShare: false);
    final map = state.toMap();
    expect(map['audio'], isFalse);
    expect(map['video'], isTrue);

    final restored = MediaState.fromMap(map);
    expect(restored.audio, isFalse);
    expect(restored.video, isTrue);

    final msg = SignalingMessage(action: 'offer', data: {'target': 'peer-1', 'sdp': 'v=0...'});
    final jsonStr = msg.toJson();
    expect(jsonStr.contains('"action":"offer"'), isTrue);

    final parsed = SignalingMessage.fromJson(jsonStr);
    expect(parsed.action, equals('offer'));
  });
}
