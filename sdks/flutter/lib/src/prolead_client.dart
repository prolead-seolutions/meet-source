import 'dart:convert';
import 'package:crypto/crypto.dart';

class ProLeadMeetClient {
  final String secret;
  final String? apiKey;
  final String? projectId;
  final String clientUrl;
  final String apiUrl;

  ProLeadMeetClient({
    required this.secret,
    this.apiKey,
    this.projectId,
    this.clientUrl = 'http://localhost:4201',
    this.apiUrl = 'http://localhost:8085/api/v1',
  });

  /// Generates a signed cryptographic participant token (plt_...)
  String generateToken({
    required String roomCode,
    required String name,
    String role = 'speaker',
    bool recordingAllowed = false,
    int ttlSeconds = 7200,
  }) {
    if (secret.isEmpty) {
      throw ArgumentError('secret is required to generate participant token');
    }

    final exp = (DateTime.now().millisecondsSinceEpoch ~/ 1000) + ttlSeconds;
    final claims = <String, dynamic>{
      'project_id': projectId,
      'room_code': roomCode.trim().toLowerCase(),
      'name': name,
      'role': role,
      'recording_allowed': recordingAllowed,
      'exp': exp,
    };

    final payloadJson = jsonEncode(claims);
    final payloadB64 = base64Url.encode(utf8.encode(payloadJson)).replaceAll('=', '');

    final hmac = Hmac(sha256, utf8.encode(secret));
    final digest = hmac.convert(utf8.encode(payloadB64));
    final sigB64 = base64Url.encode(digest.bytes).replaceAll('=', '');

    return 'plt_$payloadB64.$sigB64';
  }

  /// Builds the full meeting room URL
  String buildRoomUrl({
    required String roomCode,
    String? token,
    Map<String, String>? extraParams,
  }) {
    final base = '${clientUrl.replaceAll(RegExp(r'/+$'), '')}/room/$roomCode';
    final params = <String, String>{};
    if (token != null) params['token'] = token;
    if (extraParams != null) params.addAll(extraParams);

    if (params.isNotEmpty) {
      final query = params.entries.map((e) => '${Uri.encodeComponent(e.key)}=${Uri.encodeComponent(e.value)}').join('&');
      return '$base?$query';
    }
    return base;
  }

  /// Verifies an incoming webhook HMAC signature
  static bool verifyWebhookSignature({
    required List<int> payload,
    required String signatureHeader,
    required String secret,
  }) {
    if (secret.isEmpty || signatureHeader.isEmpty) return false;

    var rawSig = signatureHeader;
    if (signatureHeader.startsWith('sha256=')) {
      rawSig = signatureHeader.substring(7);
    }

    final hmac = Hmac(sha256, utf8.encode(secret));
    final digest = hmac.convert(payload);
    final expectedHex = digest.toString();

    return rawSig.toLowerCase() == expectedHex.toLowerCase();
  }
}
