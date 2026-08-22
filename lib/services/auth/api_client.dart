import 'dart:async';
import 'package:dio/dio.dart';
import 'token_storage.dart';

/// Base URL for the Go backend.
///
/// Platform quirks to know:
/// - Android emulator: `localhost` refers to the emulator itself, not your
///   host machine. Use `10.0.2.2` instead.
/// - iOS simulator: `localhost` works fine, it shares the host's network.
/// - Physical device (either platform): use your machine's LAN IP, e.g.
///   `http://192.168.1.50:8080`, and make sure your firewall allows it.
///
/// Override at build/run time without touching this file:
///   flutter run --dart-define=API_BASE_URL=http://192.168.1.50:8080
const String kApiBaseUrl = String.fromEnvironment(
  'API_BASE_URL',
  defaultValue: 'http://10.0.2.2:8080',
);

class ApiClient {
  ApiClient._internal() {
    _dio = Dio(BaseOptions(
      baseUrl: kApiBaseUrl,
      connectTimeout: const Duration(seconds: 10),
    ));

    _dio.interceptors.add(InterceptorsWrapper(
      onRequest: (options, handler) {
        if (_accessToken != null) {
          options.headers['Authorization'] = 'Bearer $_accessToken';
        }
        handler.next(options);
      },
      onError: (error, handler) async {
        final isAuthRoute = error.requestOptions.path.contains('/api/v1/auth/');
        final is401 = error.response?.statusCode == 401;

        // Don't try to "refresh" a 401 that came from the auth routes
        // themselves (e.g. a bad login) — that's a real auth failure,
        // not an expired access token.
        if (is401 && !isAuthRoute) {
          final retried = await _retryWithRefreshedToken(error.requestOptions);
          if (retried != null) {
            return handler.resolve(retried);
          }
        }
        handler.next(error);
      },
    ));
  }

  static final ApiClient instance = ApiClient._internal();

  late final Dio _dio;
  Dio get dio => _dio;

  String? _accessToken;
  Completer<bool>? _refreshCompleter;

  void setAccessToken(String? token) => _accessToken = token;
  String? get accessToken => _accessToken;

  Future<Response?> _retryWithRefreshedToken(RequestOptions options) async {
    final refreshed = await _refreshTokens();
    if (!refreshed) return null;
    options.headers['Authorization'] = 'Bearer $_accessToken';
    try {
      return await _dio.fetch(options);
    } catch (_) {
      return null;
    }
  }

  /// Refreshes the access token using the stored refresh token.
  ///
  /// If several requests get a 401 at the same time, they all share this
  /// single in-flight refresh instead of each firing their own call to
  /// /refresh — important because the backend rotates the token on every
  /// call, so a second concurrent refresh call would look like reuse and
  /// get the whole session revoked.
  Future<bool> _refreshTokens() async {
    if (_refreshCompleter != null) {
      return _refreshCompleter!.future;
    }
    _refreshCompleter = Completer<bool>();

    try {
      final refreshToken = await TokenStorage.getRefreshToken();
      if (refreshToken == null) {
        _refreshCompleter!.complete(false);
        return false;
      }

      final response = await _dio.post('/api/v1/auth/refresh', data: {
        'refreshToken': refreshToken,
      });

      _accessToken = response.data['accessToken'] as String;
      await TokenStorage.saveRefreshToken(response.data['refreshToken'] as String);

      _refreshCompleter!.complete(true);
      return true;
    } catch (_) {
      // Refresh failed — expired, invalid, or reuse-detected. Force a
      // fresh login rather than leaving the app in a half-authed state.
      _accessToken = null;
      await TokenStorage.clear();
      _refreshCompleter!.complete(false);
      return false;
    } finally {
      _refreshCompleter = null;
    }
  }
}
