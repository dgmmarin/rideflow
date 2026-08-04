import 'dart:async';
import 'dart:convert';

import 'package:dio/dio.dart';

/// A single decoded frame from the trip SSE stream.
///
/// [type] is the envelope type (`snapshot`, `TripMatched`, `driver_location`,
/// `eta`, …). [data] is the payload: the event's `data` object when present,
/// otherwise the whole envelope (so a `snapshot` exposes `data['trip']`).
/// [id] is the SSE `id:` field if the server tagged the frame — used to resume
/// via `Last-Event-ID` after a reconnect.
class TripStreamEvent {
  const TripStreamEvent(this.type, this.data, {this.id});
  final String type;
  final Map<String, dynamic> data;
  final String? id;
}

/// Parses a raw SSE byte stream into [TripStreamEvent]s. Frames are delimited by
/// a blank line; each carries a `data:` line with a JSON envelope `{type, ...}`
/// and, optionally, an `id:` line used for reconnect resume.
Stream<TripStreamEvent> parseSseEvents(Stream<List<int>> bytes) async* {
  var buffer = '';
  await for (final chunk in bytes) {
    buffer += utf8.decode(chunk, allowMalformed: true);
    int idx;
    while ((idx = buffer.indexOf('\n\n')) >= 0) {
      final block = buffer.substring(0, idx);
      buffer = buffer.substring(idx + 2);

      String? id;
      String? dataLine;
      for (final line in block.split('\n')) {
        if (line.startsWith('id:')) {
          id = line.substring(3).trim();
        } else if (line.startsWith('data:')) {
          dataLine = line.substring(5).trim();
        }
      }
      if (dataLine == null || dataLine.isEmpty) continue;
      try {
        final json = jsonDecode(dataLine) as Map<String, dynamic>;
        final type = json['type'] as String? ?? '';
        final data = json['data'];
        yield TripStreamEvent(
          type,
          data is Map<String, dynamic> ? data : json,
          id: id,
        );
      } catch (_) {
        // Skip malformed frames; the next keepalive/frame recovers the stream.
      }
    }
  }
}

/// Opens the trip SSE stream through the gateway and yields decoded events.
/// Passing [lastEventId] sets the `Last-Event-ID` header so the server resumes
/// the id sequence after a reconnect.
Stream<TripStreamEvent> tripEventStream(
  Dio dio,
  String tripId, {
  String? lastEventId,
}) async* {
  final resp = await dio.get<ResponseBody>(
    '/v1/trips/$tripId/stream',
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
