import 'package:flutter_test/flutter_test.dart';
import 'package:geolocator/geolocator.dart';
import 'package:mocktail/mocktail.dart';
import 'package:plugin_platform_interface/plugin_platform_interface.dart';
import 'package:rideflow/core/location/location_service.dart';

class MockGeolocatorPlatform extends Mock
    with MockPlatformInterfaceMixin
    implements GeolocatorPlatform {}

Position _pos(double lat, double lng) => Position(
      latitude: lat,
      longitude: lng,
      timestamp: DateTime.utc(2026, 1, 1),
      accuracy: 5,
      altitude: 0,
      altitudeAccuracy: 0,
      heading: 0,
      headingAccuracy: 0,
      speed: 0,
      speedAccuracy: 0,
    );

void main() {
  late MockGeolocatorPlatform platform;

  setUp(() {
    platform = MockGeolocatorPlatform();
    GeolocatorPlatform.instance = platform;
  });

  test('current() returns the device position as a GeoPoint once permitted',
      () async {
    when(() => platform.checkPermission())
        .thenAnswer((_) async => LocationPermission.whileInUse);
    when(() => platform.getCurrentPosition(
            locationSettings: any(named: 'locationSettings')))
        .thenAnswer((_) async => _pos(37.7749, -122.4194));

    const svc = GeolocatorLocationService();
    final p = await svc.current();

    expect(p.lat, 37.7749);
    expect(p.lng, -122.4194);
  });

  test('current() requests permission when initially denied, then succeeds',
      () async {
    when(() => platform.checkPermission())
        .thenAnswer((_) async => LocationPermission.denied);
    when(() => platform.requestPermission())
        .thenAnswer((_) async => LocationPermission.whileInUse);
    when(() => platform.getCurrentPosition(
            locationSettings: any(named: 'locationSettings')))
        .thenAnswer((_) async => _pos(40.0, -70.0));

    const svc = GeolocatorLocationService();
    final p = await svc.current();

    expect(p.lat, 40.0);
    verify(() => platform.requestPermission()).called(1);
  });

  test('current() throws when permission is permanently denied', () async {
    when(() => platform.checkPermission())
        .thenAnswer((_) async => LocationPermission.deniedForever);

    const svc = GeolocatorLocationService();

    expect(svc.current(), throwsA(isA<LocationPermissionDeniedException>()));
  });
}
