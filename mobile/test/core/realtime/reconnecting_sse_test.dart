import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:rideflow/core/realtime/reconnecting_sse.dart';
import 'package:rideflow/core/realtime/trip_stream.dart';

TripStreamEvent _ev(String type, {String? id}) =>
    TripStreamEvent(type, const {}, id: id);

void main() {
  // Reconnect backoff is no-op in tests; reconnect timing isn't under test.
  Future<void> noSleep(Duration _) async {}

  test('reconnects after the source errors and resumes from last id', () async {
    final seenLastIds = <String?>[];
    var connectCount = 0;

    Stream<TripStreamEvent> connect(String? lastId) async* {
      seenLastIds.add(lastId);
      connectCount++;
      if (connectCount == 1) {
        yield _ev('snapshot', id: '0');
        yield _ev('driver_location', id: '1');
        throw Exception('network drop');
      }
      // Second connection stays open so we don't busy-reconnect.
      yield _ev('driver_location', id: '2');
      await Completer<void>().future;
    }

    final got = <String>[];
    final done = Completer<void>();
    late final StreamSubscription<TripStreamEvent> sub;
    sub = reconnectingSse(connect, sleep: noSleep).listen((e) {
      got.add(e.type);
      if (got.length == 3 && !done.isCompleted) done.complete();
    });

    await done.future;
    await sub.cancel();

    // First connect has no resume id; the reconnect resumes from last id "1".
    expect(seenLastIds.first, isNull);
    expect(seenLastIds[1], '1');
    expect(got, ['snapshot', 'driver_location', 'driver_location']);
  });

  test('reports connection state transitions', () async {
    final states = <SseConnectionState>[];
    var first = true;

    Stream<TripStreamEvent> connect(String? lastId) async* {
      if (first) {
        first = false;
        yield _ev('snapshot', id: '0');
        throw Exception('drop');
      }
      yield _ev('eta', id: '1');
      await Completer<void>().future;
    }

    final done = Completer<void>();
    late final StreamSubscription<TripStreamEvent> sub;
    sub = reconnectingSse(connect, sleep: noSleep, onState: states.add)
        .listen((e) {
      if (e.type == 'eta' && !done.isCompleted) done.complete();
    });

    await done.future;
    await sub.cancel();

    expect(states.first, SseConnectionState.connecting);
    expect(states, contains(SseConnectionState.connected));
    expect(states, contains(SseConnectionState.reconnecting));
  });

  test('backoff grows exponentially and caps at maxBackoff', () async {
    final delays = <Duration>[];
    Future<void> recordSleep(Duration d) async => delays.add(d);

    // Fail five times (driving five backoff sleeps), then succeed and hold the
    // connection open. The final yield makes the generator cancellable.
    var attempts = 0;
    Stream<TripStreamEvent> connect(String? lastId) async* {
      attempts++;
      if (attempts <= 5) throw Exception('down');
      yield _ev('eta', id: '1');
      await Completer<void>().future;
    }

    final done = Completer<void>();
    late final StreamSubscription<TripStreamEvent> sub;
    sub = reconnectingSse(
      connect,
      sleep: recordSleep,
      initialBackoff: const Duration(seconds: 1),
      maxBackoff: const Duration(seconds: 8),
    ).listen((_) {
      if (!done.isCompleted) done.complete();
    });

    await done.future;
    await sub.cancel();

    // 1s, 2s, 4s, 8s, then capped at 8s.
    expect(delays[0], const Duration(seconds: 1));
    expect(delays[1], const Duration(seconds: 2));
    expect(delays[2], const Duration(seconds: 4));
    expect(delays[3], const Duration(seconds: 8));
    expect(delays[4], const Duration(seconds: 8));
  });
}
