import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'client.dart';
import 'trip_api.dart';

class DriverApi {
  DriverApi(this._dio);

  final Dio _dio;

  Future<void> goOnline({
    String productType = 'economy',
    required double lat,
    required double lng,
  }) async {
    // Backend expects {product_type, lat, lon}.
    await _dio.post('/v1/drivers/me/online',
        data: {'product_type': productType, 'lat': lat, 'lon': lng});
  }

  Future<void> goOffline() async {
    await _dio.delete('/v1/drivers/me/online');
  }

  Future<void> updateLocation({required double lat, required double lng}) async {
    await _dio.post('/v1/drivers/me/location', data: {'lat': lat, 'lon': lng});
  }

  Future<void> acceptTrip(String tripId) async {
    await _dio.post('/v1/trips/$tripId/accept');
  }

  Future<void> declineTrip(String tripId) async {
    await _dio.post('/v1/trips/$tripId/decline');
  }

  Future<Trip> arriveAtPickup(String tripId) async {
    final resp = await _dio.post('/v1/trips/$tripId/arrive');
    return Trip.fromJson(resp.data as Map<String, dynamic>);
  }

  Future<Trip> startTrip(String tripId) async {
    final resp = await _dio.post('/v1/trips/$tripId/start');
    return Trip.fromJson(resp.data as Map<String, dynamic>);
  }

  Future<Trip> completeTrip(String tripId) async {
    final resp = await _dio.post('/v1/trips/$tripId/complete');
    return Trip.fromJson(resp.data as Map<String, dynamic>);
  }
}

final driverApiProvider = Provider<DriverApi>((ref) {
  return DriverApi(ref.read(dioProvider));
});
