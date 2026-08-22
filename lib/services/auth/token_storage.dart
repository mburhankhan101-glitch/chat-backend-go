import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// Stores the refresh token in the platform secure store
/// (iOS Keychain / Android Keystore, via encrypted SharedPreferences).
///
/// The access token is deliberately NOT stored here — it lives in memory
/// only, inside [ApiClient], so it disappears automatically when the app
/// process is killed. This mirrors the "access token in memory, refresh
/// token in secure storage" split from the original spec, adapted for
/// mobile (no browser, so no httpOnly cookie).
class TokenStorage {
  static const _storage = FlutterSecureStorage(
    aOptions: AndroidOptions(encryptedSharedPreferences: true),
  );
  static const _refreshTokenKey = 'refresh_token';

  static Future<void> saveRefreshToken(String token) =>
      _storage.write(key: _refreshTokenKey, value: token);

  static Future<String?> getRefreshToken() =>
      _storage.read(key: _refreshTokenKey);

  static Future<void> clear() => _storage.delete(key: _refreshTokenKey);
}
