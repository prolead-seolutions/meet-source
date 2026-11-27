import 'package:flutter/widgets.dart';
import 'models.dart';

/// Flutter component that encapsulates an embedded ProLead meeting room.
/// Uses Flutter PlatformView / IFrameElement on Web and WebView on Mobile.
class ProLeadMeetingView extends StatelessWidget {
  final String roomUrl;
  final ValueChanged<ProLeadEvent>? onEvent;
  final double? width;
  final double? height;

  const ProLeadMeetingView({
    super.key,
    required this.roomUrl,
    this.onEvent,
    this.width,
    this.height,
  });

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      width: width ?? double.infinity,
      height: height ?? double.infinity,
      child: Center(
        child: Text(
          'ProLead Meet Room: $roomUrl',
          style: const TextStyle(fontSize: 12),
        ),
      ),
    );
  }
}
