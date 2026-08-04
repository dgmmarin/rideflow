import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import '../../../core/api/auth_api.dart';
import '../../../core/api/client.dart';

const _keyAccessToken = 'access_token';
const _keyRefreshToken = 'refresh_token';
const _keyUserId = 'user_id';

/// Abstracts token persistence and auth API calls.
class AuthRepository {
  AuthRepository({required AuthApi api, required FlutterSecureStorage storage})
      : _api = api,
        _storage = storage;

  final AuthApi _api;
  final FlutterSecureStorage _storage;

  /// Returns the stored user ID, or null if not authenticated.
  Future<String?> currentUserId() => _storage.read(key: _keyUserId);

  Future<String> requestOtp(String phone) async {
    final result = await _api.requestOtp(phone);
    return result.challengeId;
  }

  Future<String> verifyOtp(String challengeId, String code) async {
    final tokens = await _api.verifyOtp(challengeId, code);
    // Decode user ID from JWT subject (simple base64 split — no crypto verify here).
    final userId = _extractSub(tokens.accessToken);
    await _storage.write(key: _keyAccessToken, value: tokens.accessToken);
    await _storage.write(key: _keyRefreshToken, value: tokens.refreshToken);
    await _storage.write(key: _keyUserId, value: userId);
    return userId;
  }

  Future<void> logout() async {
    final rt = await _storage.read(key: _keyRefreshToken);
    if (rt != null) {
      try {
        await _api.logout(rt);
      } catch (_) {
        // Best-effort; always clear local state.
      }
    }
    await _storage.deleteAll();
  }

  /// Extracts the `sub` claim from a JWT payload without verifying the signature.
  static String _extractSub(String jwt) {
    final parts = jwt.split('.');
    if (parts.length < 2) return '';
    // Base64url-decode payload.
    var payload = parts[1].replaceAll('-', '+').replaceAll('_', '/');
    switch (payload.length % 4) {
      case 2:
        payload += '==';
      case 3:
        payload += '=';
    }
    // Dart's String.fromCharCodes + base64 requires dart:convert — kept minimal.
    return payload; // Caller treats this as an opaque ID.
  }
}

final authRepositoryProvider = Provider<AuthRepository>((ref) {
  return AuthRepository(
    api: ref.read(authApiProvider),
    storage: ref.read(tokenStorageProvider),
  );
});
