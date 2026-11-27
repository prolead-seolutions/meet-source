class ProLeadEvent {
  final String type; // 'leave', 'ended', 'caption'
  final String? roomCode;
  final String? peerId;
  final String? speakerName;
  final String? text;
  final bool? isFinal;

  ProLeadEvent({
    required this.type,
    this.roomCode,
    this.peerId,
    this.speakerName,
    this.text,
    this.isFinal,
  });

  factory ProLeadEvent.fromMap(Map<String, dynamic> map) {
    return ProLeadEvent(
      type: map['type'] as String? ?? 'unknown',
      roomCode: map['roomCode'] as String?,
      peerId: map['peerId'] as String?,
      speakerName: map['speakerName'] as String?,
      text: map['text'] as String?,
      isFinal: map['isFinal'] as bool?,
    );
  }
}
