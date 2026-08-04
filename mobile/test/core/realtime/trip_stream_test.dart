import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:rideflow/core/realtime/trip_stream.dart';

Stream<List<int>> _bytes(List<String> chunks) async* {
  for (final c in chunks) {
    yield utf8.encode(c);
  }
}

void main() {
  test('parses snapshot then driver_location frames', () async {
    final raw = [
      'data: {"type":"snapshot","trip":{"id":"t1","state":"MATCHED"}}\n\n',
      'data: {"type":"driver_location","data":{"driver_id":"d1","lat":37.78,"lng":-122.41}}\n\n',
    ];
    final events = await parseSseEvents(_bytes(raw)).toList();

    expect(events.length, 2);
    expect(events[0].type, 'snapshot');
    expect((events[0].data['trip'] as Map)['state'], 'MATCHED');
    expect(events[1].type, 'driver_location');
    expect(events[1].data['lat'], 37.78);
  });

  test('reassembles a frame split across byte chunks', () async {
    final raw = [
      'data: {"type":"driver_loc',
      'ation","data":{"lat":40.1,"lng":-74.2}}\n',
      '\n',
    ];
    final events = await parseSseEvents(_bytes(raw)).toList();

    expect(events.length, 1);
    expect(events[0].type, 'driver_location');
    expect(events[0].data['lng'], -74.2);
  });

  test('skips malformed frames without aborting the stream', () async {
    final raw = [
      'data: not-json\n\n',
      'data: {"type":"eta","data":{"eta_seconds":123}}\n\n',
    ];
    final events = await parseSseEvents(_bytes(raw)).toList();

    expect(events.length, 1);
    expect(events[0].type, 'eta');
    expect(events[0].data['eta_seconds'], 123);
  });

  test('captures the SSE id field for reconnect resume', () async {
    final raw = [
      'id: 0\ndata: {"type":"snapshot","trip":{"id":"t1"}}\n\n',
      'id: 1\ndata: {"type":"driver_location","data":{"lat":1.0,"lng":2.0}}\n\n',
      'data: {"type":"eta","data":{"eta_seconds":60}}\n\n',
    ];
    final events = await parseSseEvents(_bytes(raw)).toList();

    expect(events[0].id, '0');
    expect(events[1].id, '1');
    expect(events[2].id, isNull); // no id line → null
  });
}
