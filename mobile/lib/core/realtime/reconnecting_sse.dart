import 'dart:async';

import 'trip_stream.dart';

/// Connection lifecycle of a [reconnectingSse] stream, surfaced so the UI can
/// show a "reconnecting…" hint without coupling to the transport.
enum SseConnectionState { connecting, connected, reconnecting }

/// Opens an SSE connection, resuming from [lastEventId] when the server tagged
/// frames with `id:`. Returning a stream that errors or completes triggers a
/// reconnect by [reconnectingSse].
typedef SseConnector = Stream<TripStreamEvent> Function(String? lastEventId);

/// Wraps an [SseConnector] with automatic reconnection and `Last-Event-ID`
/// resume. SSE connections die on any network blip; without this the live trip
/// view silently freezes. On error or clean close we reconnect with capped
/// exponential backoff, replaying the last seen id so the server continues the
/// sequence.
///
/// The returned stream never completes on its own — cancel its subscription to
/// stop (cancellation propagates through the `await`s, ending the generator).
/// [onState] reports lifecycle transitions; [sleep] is injectable for tests.
Stream<TripStreamEvent> reconnectingSse(
  SseConnector connect, {
  void Function(SseConnectionState)? onState,
  Duration initialBackoff = const Duration(seconds: 1),
  Duration maxBackoff = const Duration(seconds: 30),
  Future<void> Function(Duration) sleep = _wait,
}) async* {
  String? lastId;
  var attempt = 0;

  while (true) {
    onState?.call(
      attempt == 0 ? SseConnectionState.connecting : SseConnectionState.reconnecting,
    );
    try {
      await for (final ev in connect(lastId)) {
        if (attempt != 0) attempt = 0;
        onState?.call(SseConnectionState.connected);
        if (ev.id != null && ev.id!.isNotEmpty) lastId = ev.id;
        yield ev;
      }
      // Server closed the stream cleanly — reconnect like a network drop.
    } catch (_) {
      // Connection error — fall through to backoff + reconnect.
    }
    attempt++;
    await sleep(_backoffFor(attempt, initialBackoff, maxBackoff));
  }
}

/// Exponential backoff capped at [max]: initial, 2×, 4×, … (attempt is 1-based).
Duration _backoffFor(int attempt, Duration initial, Duration max) {
  // Cap the shift so the multiplier can't overflow on a long outage.
  final shift = (attempt - 1).clamp(0, 30);
  final millis = initial.inMilliseconds * (1 << shift);
  return millis >= max.inMilliseconds ? max : Duration(milliseconds: millis);
}

Future<void> _wait(Duration d) => Future<void>.delayed(d);
