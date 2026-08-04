import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:geolocator/geolocator.dart';

/// A geographic point. Dependency-free so `core` carries no feature imports.
class GeoPoint {
  const GeoPoint(this.lat, this.lng);
  final double lat;
  final double lng;

  @override
  String toString() => 'GeoPoint($lat, $lng)';
}

/// Thrown when the user (or platform) refuses location access.
class LocationPermissionDeniedException implements Exception {
  const LocationPermissionDeniedException(this.message);
  final String message;
  @override
  String toString() => 'LocationPermissionDeniedException: $message';
}

/// Abstraction over device GPS so notifiers/widgets can be driven by a fake in
/// tests. The real implementation reads the platform location; on the Android
/// emulator that is whatever was set via `adb emu geo fix <lng> <lat>`.
abstract class LocationService {
  Future<GeoPoint> current();
  Stream<GeoPoint> stream();
}

/// [LocationService] backed by the geolocator plugin.
class GeolocatorLocationService implements LocationService {
  const GeolocatorLocationService();

  Future<void> _ensurePermission() async {
    var permission = await Geolocator.checkPermission();
    if (permission == LocationPermission.denied) {
      permission = await Geolocator.requestPermission();
    }
    if (permission == LocationPermission.denied ||
        permission == LocationPermission.deniedForever) {
      throw const LocationPermissionDeniedException('location permission denied');
    }
  }

  @override
  Future<GeoPoint> current() async {
    await _ensurePermission();
    final p = await Geolocator.getCurrentPosition();
    return GeoPoint(p.latitude, p.longitude);
  }

  @override
  Stream<GeoPoint> stream() async* {
    await _ensurePermission();
    yield* Geolocator.getPositionStream()
        .map((p) => GeoPoint(p.latitude, p.longitude));
  }
}

final locationServiceProvider =
    Provider<LocationService>((_) => const GeolocatorLocationService());
