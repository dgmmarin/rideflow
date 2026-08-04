import 'dart:async';

import 'package:dio/dio.dart';
import 'package:latlong2/latlong.dart';

import 'trip_stream.dart';

/// A ride offer pushed to a driver over SSE.
class DriverOffer {
  const DriverOffer({
    required this.tripId,
    required this.pickup,
    required this.dropoff,
    required this.productType,
    required this.expiresAt,
  });

  final String tripId;
  final LatLng pickup;

  /// The destination is unknown at offer time — matching only knows the pickup.
  /// The driver app resolves it from the full trip after accepting.
  final LatLng? dropoff;
  final String productType;
  final DateTime expiresAt;

  factory DriverOffer.fromJson(Map<String, dynamic> d) {
    LatLng pt(Map<String, dynamic> m) =>
        LatLng((m['lat'] as num).toDouble(), (m['lng'] as num).toDouble());
    final rawDropoff = d['dropoff'];
    return DriverOffer(
      tripId: d['trip_id'] as String,
      pickup: pt(d['pickup'] as Map<String, dynamic>),
      dropoff: rawDropoff is Map<String, dynamic> ? pt(rawDropoff) : null,
      productType: d['product_type'] as String? ?? 'economy',
      expiresAt: DateTime.tryParse(d['expires_at'] as String? ?? '') ??
          DateTime.now().add(const Duration(seconds: 30)),
    );
  }
}

/// Opens the driver SSE stream (`GET /v1/drivers/me/stream`) and yields raw
/// envelope events: `{type:"offer",data:{...}}` and `{type:"offer_revoked",...}`.
/// Passing [lastEventId] sets the `Last-Event-ID` header so the server resumes
/// the id sequence after a reconnect.
Stream<TripStreamEvent> driverEventStream(Dio dio, {String? lastEventId}) async* {
  final resp = await dio.get<ResponseBody>(
    '/v1/drivers/me/stream',
    options: Options(
      responseType: ResponseType.stream,
      headers: {
        'Accept': 'text/event-stream',
        if (lastEventId != null) 'Last-Event-ID': lastEventId,
      },
    ),
  );
  final body = resp.data;
  if (body == null) return;
  yield* parseSseEvents(body.stream.map((u8) => u8.toList()));
}
