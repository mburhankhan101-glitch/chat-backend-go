import 'package:dio/dio.dart';
import 'package:flutter/foundation.dart';
import 'api_client.dart';
import 'token_storage.dart';
import '/models/app_user.dart';

/// Thrown on any auth failure. `message` is safe to show directly to the
/// user — the backend already returns generic, non-enumerating messages.
class AuthException implements Exception {
  final String message;
  AuthException(this.message);
  @override
  String toString() => message;
}

/// Singleton so every screen shares the same signed-in state. Extends
/// ChangeNotifier so widgets (like AuthGate) can listen and rebuild
/// automatically on sign-in/sign-out — replacing what
/// FirebaseAuth.authStateChanges() used to do.
class AuthService extends ChangeNotifier {
  AuthService._internal();
  static final AuthService instance = AuthService._internal();

  final Dio _dio = ApiClient.instance.dio;

  AppUser? _currentUser;
  AppUser? getCurrentUser() => _currentUser;

  // NEW: tracked locally so ChatService can read the in-memory access
  // token for the WebSocket handshake (?token=...), without needing to
  // know whether ApiClient exposes a getter for its own copy.
  String? _accessToken;
  String? get accessToken => _accessToken;

  Future<AppUser> signUpWithEmailPassword(
    String email,
    String password, {
    String displayName = '',
  }) async {
    try {
      await _dio.post(
        '/api/v1/auth/register',
        data: {
          'email': email,
          'password': password,
          'displayName': displayName,
        },
      );
      return await signInWithEmailPassword(email, password);
    } on DioException catch (e) {
      throw AuthException(_extractError(e));
    }
  }

  Future<AppUser> signInWithEmailPassword(String email, String password) async {
    try {
      final response = await _dio.post(
        '/api/v1/auth/login',
        data: {'email': email, 'password': password},
      );

      final data = response.data as Map<String, dynamic>;
      _accessToken = data['accessToken'] as String;
      ApiClient.instance.setAccessToken(_accessToken!);
      await TokenStorage.saveRefreshToken(data['refreshToken'] as String);

      _currentUser = AppUser.fromJson(data['user'] as Map<String, dynamic>);
      notifyListeners();
      return _currentUser!;
    } on DioException catch (e) {
      throw AuthException(_extractError(e));
    }
  }

  /// Call once on app startup to silently restore a session. AuthGate
  /// does this for you already — see below.
  Future<AppUser?> tryRestoreSession() async {
    final refreshToken = await TokenStorage.getRefreshToken();
    if (refreshToken == null) return null;

    try {
      final response = await _dio.post(
        '/api/v1/auth/refresh',
        data: {'refreshToken': refreshToken},
      );
      final data = response.data as Map<String, dynamic>;
      _accessToken = data['accessToken'] as String;
      ApiClient.instance.setAccessToken(_accessToken!);
      await TokenStorage.saveRefreshToken(data['refreshToken'] as String);

      final me = await _dio.get('/api/v1/me');
      _currentUser = AppUser.fromJson(me.data as Map<String, dynamic>);
      notifyListeners();
      return _currentUser;
    } catch (_) {
      await TokenStorage.clear();
      _accessToken = null;
      ApiClient.instance.setAccessToken(null);
      return null;
    }
  }

  Future<void> signOut() async {
    final refreshToken = await TokenStorage.getRefreshToken();
    if (refreshToken != null) {
      try {
        await _dio.post(
          '/api/v1/auth/logout',
          data: {'refreshToken': refreshToken},
        );
      } catch (_) {
        // Best-effort — clear local state either way.
      }
    }
    _accessToken = null;
    ApiClient.instance.setAccessToken(null);
    await TokenStorage.clear();
    _currentUser = null;
    notifyListeners();
  }

  String _extractError(DioException e) {
    final data = e.response?.data;
    if (data is Map && data['error'] is String) {
      return data['error'] as String;
    }
    return 'Something went wrong. Please try again.';
  }
}
