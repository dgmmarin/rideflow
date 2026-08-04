import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:latlong2/latlong.dart';

import '../maps/polyline.dart';
import 'client.dart';

/// A place suggestion from autocomplete.
class PlaceSuggestion {
  const PlaceSuggestion({
    required this.placeId,
    required this.primaryText,
    required this.secondaryText,
  });

  final String placeId;
  final String primaryText;
  final String secondaryText;

  factory PlaceSuggestion.fromJson(Map<String, dynamic> json) => PlaceSuggestion(
        placeId: json['place_id'] as String,
        primaryText: json['primary_text'] as String,
        secondaryText: json['secondary_text'] as String,
      );
}

/// Route metrics plus decoded geometry.
class RouteInfo {
  const RouteInfo({
    required this.distanceM,
    required this.durationS,
    required this.polyline,
  });

  final int distanceM;
  final int durationS;
  final List<LatLng> polyline;
}

/// Client for the maps service (`/v1/maps/*`), proxied by the gateway.
class MapsApi {
  MapsApi(this._dio);

  final Dio _dio;

  Future<List<PlaceSuggestion>> autocomplete(String query, {LatLng? near}) async {
    final resp = await _dio.get('/v1/maps/autocomplete', queryParameters: {
      'q': query,
      if (near != null) 'lat': near.latitude,
      if (near != null) 'lng': near.longitude,
    });
    final list = (resp.data as List).cast<Map<String, dynamic>>();
    return list.map(PlaceSuggestion.fromJson).toList();
  }

  Future<LatLng> place(String placeId) async {
    final resp = await _dio.get('/v1/maps/place/$placeId');
    final m = resp.data as Map<String, dynamic>;
    return LatLng((m['lat'] as num).toDouble(), (m['lng'] as num).toDouble());
  }

  Future<RouteInfo> route(LatLng from, LatLng to) async {
    final resp = await _dio.get('/v1/maps/route', queryParameters: {
      'from_lat': from.latitude,
      'from_lng': from.longitude,
      'to_lat': to.latitude,
      'to_lng': to.longitude,
    });
    final m = resp.data as Map<String, dynamic>;
    return RouteInfo(
      distanceM: (m['distance_m'] as num).toInt(),
      durationS: (m['duration_s'] as num).toInt(),
      polyline: decodePolyline(m['polyline'] as String? ?? ''),
    );
  }
}

final mapsApiProvider = Provider<MapsApi>((ref) => MapsApi(ref.read(dioProvider)));
