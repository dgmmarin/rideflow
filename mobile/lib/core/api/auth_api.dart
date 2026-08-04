import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'client.dart';

/// Raw API calls for the auth service (no token required).
class AuthApi {
  AuthApi(this._dio);

  final Dio _dio;

  Future<({String challengeId, DateTime expiresAt})> requestOtp(
      String phone) async {
    final resp = await _dio.post('/v1/auth/otp', data: {'phone': phone});
    return (
      challengeId: resp.data['challenge_id'] as String,
      expiresAt: DateTime.parse(resp.data['expires_at'] as String),
    );
  }

  Future<({String accessToken, String refreshToken})> verifyOtp(
      String challengeId, String code) async {
    final resp = await _dio.post('/v1/auth/verify', data: {
      'challenge_id': challengeId,
      'code': code,
    });
    return (
      accessToken: resp.data['access_token'] as String,
      refreshToken: resp.data['refresh_token'] as String,
    );
  }

  Future<({String accessToken, String refreshToken})> refresh(
      String refreshToken) async {
    final resp = await _dio.post('/v1/auth/refresh',
        data: {'refresh_token': refreshToken});
    return (
      accessToken: resp.data['access_token'] as String,
      refreshToken: resp.data['refresh_token'] as String,
    );
  }

  Future<void> logout(String refreshToken) async {
    await _dio.post('/v1/auth/logout', data: {'refresh_token': refreshToken});
  }
}

final authApiProvider = Provider<AuthApi>((ref) {
  return AuthApi(ref.read(dioProvider));
});
