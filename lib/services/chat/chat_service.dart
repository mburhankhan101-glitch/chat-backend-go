import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:web_socket_channel/web_socket_channel.dart';

import 'package:projects/models/message.dart';
import 'package:projects/services/auth/auth_service.dart';
import 'package:projects/services/auth/api_client.dart';

/// Real-time chat over WebSocket + REST history/contacts. Replaces the old
/// Firestore-listener-based ChatService entirely — no cloud_firestore
/// imports here.
///
/// Singleton, same pattern as AuthService.instance, so every screen shares
/// one live connection.
class ChatService extends ChangeNotifier {
  ChatService._internal();
  static final ChatService instance = ChatService._internal();

  WebSocketChannel? _channel;
  StreamSubscription? _sub;

  bool _connected = false;
  bool get isConnected => _connected;

  int _reconnectAttempts = 0;
  Timer? _reconnectTimer;
  bool _manuallyDisconnected = false;

  final _messageController = StreamController<ChatMessage>.broadcast();
  final _typingController = StreamController<TypingEvent>.broadcast();
  final _errorController = StreamController<String>.broadcast();

  /// Incoming messages — both echoes of our own sends (for optimistic-UI
  /// reconciliation) and messages pushed from the other participant.
  Stream<ChatMessage> get messages => _messageController.stream;
  Stream<TypingEvent> get typingEvents => _typingController.stream;
  Stream<String> get errors => _errorController.stream;

  Uri _wsUri(String token) {
    final httpUri = Uri.parse(ApiClient.instance.dio.options.baseUrl);
    final wsScheme = httpUri.scheme == 'https' ? 'wss' : 'ws';
    return httpUri.replace(
      scheme: wsScheme,
      path: '/ws',
      queryParameters: {'token': token},
    );
  }

  /// Call after successful login / signup / tryRestoreSession() — at the
  /// UI/call-site layer, not from inside AuthService (avoids the circular
  /// import between auth_service.dart and chat_service.dart).
  void connect() {
    _manuallyDisconnected = false;
    _openSocket();
  }

  void _openSocket() {
    final token = AuthService.instance.accessToken;
    if (token == null) {
      // No session — nothing to connect with. The UI should call connect()
      // again after a fresh login/refresh instead of retrying blindly here.
      return;
    }

    _sub?.cancel();
    _channel?.sink.close();

    try {
      _channel = WebSocketChannel.connect(_wsUri(token));
    } catch (_) {
      _scheduleReconnect();
      return;
    }

    _connected = true;
    _reconnectAttempts = 0;
    notifyListeners();

    _sub = _channel!.stream.listen(
      _handleRawMessage,
      onError: (_) => _handleDisconnect(),
      onDone: _handleDisconnect,
      cancelOnError: true,
    );
  }

  void _handleDisconnect() {
    if (!_connected) return; // already handled
    _connected = false;
    notifyListeners();
    if (!_manuallyDisconnected) {
      _scheduleReconnect();
    }
  }

  void _scheduleReconnect() {
    _reconnectTimer?.cancel();
    // Exponential backoff, capped at 30s: 1, 2, 4, 8, 16, 30, 30, ...
    const delays = [1, 2, 4, 8, 16, 30];
    final delaySeconds = delays[_reconnectAttempts.clamp(0, delays.length - 1)];
    _reconnectAttempts++;
    _reconnectTimer = Timer(Duration(seconds: delaySeconds), () {
      if (!_manuallyDisconnected) _openSocket();
    });
  }

  void _handleRawMessage(dynamic raw) {
    final Map<String, dynamic> json;
    try {
      json = jsonDecode(raw as String) as Map<String, dynamic>;
    } catch (_) {
      return; // malformed frame — ignore rather than crash the stream
    }

    switch (json['type']) {
      case 'message':
        _messageController.add(ChatMessage.fromJson(json));
        break;
      case 'typing':
        _typingController.add(TypingEvent.fromJson(json));
        break;
      case 'error':
        _errorController.add(json['error'] as String? ?? 'unknown error');
        break;
    }
  }

  /// Send a chat message over the open WebSocket. The server persists it
  /// first and echoes back the canonical id/createdAt via the `messages`
  /// stream — treat that echo as the source of truth, not this call.
  void sendMessage({required String receiverId, required String content}) {
    _channel?.sink.add(
      jsonEncode({
        'type': 'send_message',
        'receiverId': receiverId,
        'content': content,
      }),
    );
  }

  void sendTyping({required String receiverId, required bool isTyping}) {
    _channel?.sink.add(
      jsonEncode({
        'type': 'typing',
        'receiverId': receiverId,
        'isTyping': isTyping,
      }),
    );
  }

  /// Call on signOut() — at the UI/call-site layer, same as connect().
  void disconnect() {
    _manuallyDisconnected = true;
    _reconnectTimer?.cancel();
    _sub?.cancel();
    _channel?.sink.close();
    _connected = false;
    notifyListeners();
  }

  // ---- REST: conversations, history, contacts ----

  Future<List<ConversationSummary>> getConversations() async {
    final res = await ApiClient.instance.dio.get('/api/v1/conversations');
    return (res.data as List)
        .map((e) => ConversationSummary.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  /// [before]: RFC3339 cursor for pagination (fetch messages older than this).
  /// [limit]: default 50, max 100 (server-enforced).
  Future<List<ChatMessage>> getMessages(
    String otherUserId, {
    DateTime? before,
    int limit = 50,
  }) async {
    final res = await ApiClient.instance.dio.get(
      '/api/v1/conversations/$otherUserId/messages',
      queryParameters: {
        if (before != null) 'before': before.toUtc().toIso8601String(),
        'limit': limit,
      },
    );
    return (res.data as List)
        .map((e) => ChatMessage.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  Future<List<ChatUser>> getUsers() async {
    final res = await ApiClient.instance.dio.get('/api/v1/users');
    return (res.data as List)
        .map((e) => ChatUser.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  @override
  void dispose() {
    _reconnectTimer?.cancel();
    _sub?.cancel();
    _channel?.sink.close();
    _messageController.close();
    _typingController.close();
    _errorController.close();
    super.dispose();
  }
}
