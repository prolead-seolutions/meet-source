import 'dart:async';
import 'dart:convert';
import 'dart:io';

/// State of local media tracks in a WebRTC session
class MediaState {
  final bool audio;
  final bool video;
  final bool screenShare;

  const MediaState({
    this.audio = true,
    this.video = true,
    this.screenShare = false,
  });

  Map<String, dynamic> toMap() => {
    'audio': audio,
    'video': video,
    'screen_share': screenShare,
  };

  factory MediaState.fromMap(Map<String, dynamic> map) => MediaState(
    audio: map['audio'] as bool? ?? true,
    video: map['video'] as bool? ?? true,
    screenShare: map['screen_share'] as bool? ?? false,
  );
}

/// Message types received or sent over the ProLead signaling channel
class SignalingMessage {
  final String action;
  final Map<String, dynamic> data;

  SignalingMessage({required this.action, required this.data});

  factory SignalingMessage.fromJson(String jsonStr) {
    final map = jsonDecode(jsonStr) as Map<String, dynamic>;
    return SignalingMessage(
      action: map['action'] as String? ?? '',
      data: map['data'] is Map<String, dynamic> ? map['data'] as Map<String, dynamic> : map,
    );
  }

  String toJson() => jsonEncode({'action': action, ...data});
}

/// Native signaling client that connects directly to ProLead Meet WebSocket server
/// for zero-webview, pure-native mobile calls.
class ProLeadNativeSignalingClient {
  final String wsUrl;
  final String roomCode;
  final String participantName;
  final String? token;

  WebSocket? _socket;
  final StreamController<SignalingMessage> _messageController = StreamController<SignalingMessage>.broadcast();
  final StreamController<bool> _connectionStateController = StreamController<bool>.broadcast();

  ProLeadNativeSignalingClient({
    required this.wsUrl,
    required this.roomCode,
    required this.participantName,
    this.token,
  });

  Stream<SignalingMessage> get messages => _messageController.stream;
  Stream<bool> get isConnected => _connectionStateController.stream;
  bool get connected => _socket != null && _socket!.readyState == WebSocket.open;

  /// Connect to the signaling server
  Future<void> connect() async {
    final uri = Uri.parse(wsUrl);
    final queryParams = Map<String, String>.from(uri.queryParameters);
    queryParams['room'] = roomCode;
    queryParams['name'] = participantName;
    if (token != null) {
      queryParams['token'] = token!;
    }
    final connectionUri = uri.replace(queryParameters: queryParams);

    _socket = await WebSocket.connect(connectionUri.toString());
    _connectionStateController.add(true);

    _socket!.listen(
      (data) {
        if (data is String) {
          try {
            final msg = SignalingMessage.fromJson(data);
            _messageController.add(msg);
          } catch (_) {
            // Ignore malformed non-signaling frames
          }
        }
      },
      onDone: () {
        _connectionStateController.add(false);
        _socket = null;
      },
      onError: (err) {
        _connectionStateController.add(false);
        _socket = null;
      },
    );
  }

  /// Send WebRTC SDP Offer
  void sendOffer(String targetPeerId, String sdp) {
    _send({
      'action': 'offer',
      'target': targetPeerId,
      'sdp': sdp,
    });
  }

  /// Send WebRTC SDP Answer
  void sendAnswer(String targetPeerId, String sdp) {
    _send({
      'action': 'answer',
      'target': targetPeerId,
      'sdp': sdp,
    });
  }

  /// Send ICE Candidate
  void sendIceCandidate(String targetPeerId, Map<String, dynamic> candidate) {
    _send({
      'action': 'candidate',
      'target': targetPeerId,
      'candidate': candidate,
    });
  }

  /// Broadcast local mute/video state
  void updateMediaState(MediaState state) {
    _send({
      'action': 'media_state',
      'state': state.toMap(),
    });
  }

  /// Leave the meeting
  void leave() {
    _send({'action': 'leave'});
    close();
  }

  void _send(Map<String, dynamic> payload) {
    if (connected) {
      _socket?.add(jsonEncode(payload));
    }
  }

  /// Close connection and streams
  Future<void> close() async {
    await _socket?.close();
    _socket = null;
  }

  void dispose() {
    close();
    _messageController.close();
    _connectionStateController.close();
  }
}
