import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:rideflow/core/realtime/driver_stream.dart';
import 'package:rideflow/core/realtime/trip_stream.dart';

Stream<List<int>> _bytes(List<String> chunks) async* {
  for (final c in chunks) {
    yield utf8.encode(c);
  }
}

void main() {
  test('DriverOffer.fromJson parses pickup/dropoff/product/expiry', () {
    final o = DriverOffer.fromJson({
      'trip_id': 't-1',
      'pickup': {'lat': 37.7749, 'lng': -122.4194},
      'dropoff': {'lat': 37.8044, 'lng': -122.2712},
      'product_type': 'economy',
      'expires_at': '2026-06-17T13:00:00Z',
    });

    expect(o.tripId, 't-1');
    expect(o.pickup.latitude, 37.7749);
    expect(o.dropoff!.longitude, -122.2712);
    expect(o.productType, 'economy');
    expect(o.expiresAt.toUtc().hour, 13);
  });

  test('DriverOffer.fromJson tolerates a missing dropoff (real backend shape)',
      () {
    // matching never knows the dropoff, so its offer envelope omits it.
    final o = DriverOffer.fromJson({
      'trip_id': 't-2',
      'pickup': {'lat': 37.7749, 'lng': -122.4194},
      'product_type': 'economy',
      'expires_at': '2026-06-17T13:00:00Z',
    });

    expect(o.tripId, 't-2');
    expect(o.pickup.latitude, 37.7749);
    expect(o.dropoff, isNull);
  });

  test('offer frame round-trips through the SSE parser', () async {
    final raw = [
      'data: {"type":"offer","data":{"trip_id":"t-9","pickup":{"lat":1.0,"lng":2.0},'
          '"dropoff":{"lat":3.0,"lng":4.0},"product_type":"comfort","expires_at":"2026-06-17T13:00:00Z"}}\n\n',
    ];
    final events = await parseSseEvents(_bytes(raw)).toList();

    expect(events.length, 1);
    expect(events[0].type, 'offer');
    final offer = DriverOffer.fromJson(events[0].data);
    expect(offer.tripId, 't-9');
    expect(offer.productType, 'comfort');
    expect(offer.pickup.longitude, 2.0);
  });
}
