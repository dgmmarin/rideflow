import 'package:flutter/material.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:latlong2/latlong.dart';

/// Kinds of markers the ride map can render.
enum MarkerKind { me, pickup, dropoff, driver }

/// A point to mark on the map.
class MapMarker {
  const MapMarker({required this.point, required this.kind});
  final LatLng point;
  final MarkerKind kind;
}

/// Provider-agnostic map surface (ADR-008). The default implementation renders
/// flutter_map with OpenStreetMap tiles (keyless); a Google implementation can
/// be slotted in behind [rideMapBuilderProvider] without touching the screens.
abstract class RideMapBuilder {
  Widget build({
    required LatLng center,
    double zoom,
    List<MapMarker> markers,
    List<LatLng> route,
    MapController? controller,
    void Function(LatLng point)? onLongPress,
  });
}

/// flutter_map + OpenStreetMap implementation.
class OsmMapBuilder implements RideMapBuilder {
  const OsmMapBuilder();

  @override
  Widget build({
    required LatLng center,
    double zoom = 14,
    List<MapMarker> markers = const [],
    List<LatLng> route = const [],
    MapController? controller,
    void Function(LatLng point)? onLongPress,
  }) {
    return FlutterMap(
      mapController: controller,
      options: MapOptions(
        initialCenter: center,
        initialZoom: zoom,
        onLongPress:
            onLongPress == null ? null : (_, point) => onLongPress(point),
      ),
      children: [
        TileLayer(
          urlTemplate: 'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
          userAgentPackageName: 'com.rideflow.rideflow',
        ),
        if (route.length >= 2)
          PolylineLayer(
            polylines: [
              Polyline(points: route, strokeWidth: 4, color: Colors.blue),
            ],
          ),
        MarkerLayer(markers: markers.map(_toMarker).toList()),
      ],
    );
  }

  Marker _toMarker(MapMarker m) {
    final (icon, color) = switch (m.kind) {
      MarkerKind.me => (Icons.my_location, Colors.blue),
      MarkerKind.pickup => (Icons.trip_origin, Colors.green),
      MarkerKind.dropoff => (Icons.location_on, Colors.red),
      MarkerKind.driver => (Icons.local_taxi, Colors.black),
    };
    return Marker(
      point: m.point,
      width: 40,
      height: 40,
      child: Icon(icon, color: color, size: 32),
    );
  }
}

/// Selects the map implementation. Default OSM (keyless); switch with
/// --dart-define=MAP_PROVIDER=google once that adapter is wired (ADR-008).
final rideMapBuilderProvider = Provider<RideMapBuilder>((_) {
  // ignore: unused_local_variable
  const provider = String.fromEnvironment('MAP_PROVIDER', defaultValue: 'osm');
  return const OsmMapBuilder();
});
