import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// Which flavor is running — injected at startup via [ProviderScope.overrides].
enum AppFlavor { rider, driver }

final appFlavorProvider = Provider<AppFlavor>((_) {
  throw UnimplementedError('appFlavorProvider must be overridden in main');
});

const _storageKeyAccessToken = 'access_token';
const _storageKeyRefreshToken = 'refresh_token';

/// Secure token storage.
final tokenStorageProvider = Provider<FlutterSecureStorage>((_) {
  return const FlutterSecureStorage();
});

/// Base URL for the gateway; override in tests or for different environments.
final gatewayUrlProvider = Provider<String>((_) {
  return const String.fromEnvironment('GATEWAY_URL',
      defaultValue: 'http://localhost:8080');
});

/// Configured Dio client with auth interceptor.
final dioProvider = Provider<Dio>((ref) {
  final baseUrl = ref.read(gatewayUrlProvider);
  final storage = ref.read(tokenStorageProvider);

  final dio = Dio(BaseOptions(
    baseUrl: baseUrl,
    connectTimeout: const Duration(seconds: 10),
    receiveTimeout: const Duration(seconds: 30),
    headers: {'Content-Type': 'application/json'},
  ));

  dio.interceptors.add(_AuthInterceptor(dio, storage, baseUrl));
  return dio;
});

/// Injects Bearer token and handles 401 → refresh → retry.
class _AuthInterceptor extends Interceptor {
  _AuthInterceptor(this._dio, this._storage, this._baseUrl);

  final Dio _dio;
  final FlutterSecureStorage _storage;
  final String _baseUrl;

  @override
  Future<void> onRequest(
    RequestOptions options,
    RequestInterceptorHandler handler,
  ) async {
    final token = await _storage.read(key: _storageKeyAccessToken);
    if (token != null) {
      options.headers['Authorization'] = 'Bearer $token';
    }
    handler.next(options);
  }

  @override
  Future<void> onError(
    DioException err,
    ErrorInterceptorHandler handler,
  ) async {
    if (err.response?.statusCode != 401) {
      handler.next(err);
      return;
    }
    // Try to refresh.
    final refreshToken = await _storage.read(key: _storageKeyRefreshToken);
    if (refreshToken == null) {
      // No refresh token — signal caller to log out.
      await _storage.deleteAll();
      handler.next(err);
      return;
    }
    try {
      final resp = await Dio(BaseOptions(baseUrl: _baseUrl)).post(
        '/v1/auth/refresh',
        data: {'refresh_token': refreshToken},
      );
      final newAccess = resp.data['access_token'] as String;
      final newRefresh = resp.data['refresh_token'] as String;
      await _storage.write(key: _storageKeyAccessToken, value: newAccess);
      await _storage.write(key: _storageKeyRefreshToken, value: newRefresh);

      // Retry original request with new token.
      err.requestOptions.headers['Authorization'] = 'Bearer $newAccess';
      final retried = await _dio.fetch(err.requestOptions);
      handler.resolve(retried);
    } on DioException {
      await _storage.deleteAll();
      handler.next(err);
    }
  }
}
