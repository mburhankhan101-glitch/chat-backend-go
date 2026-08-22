/// Plain DateTime-based chat models, matching the Go backend's JSON exactly
/// (camelCase field names). The real backend (GetConversationsForUser in
/// internal/chat/repository.go) returns flat ConversationSummary fields, so
/// these models parse that directly.
library;

class ChatMessage {
  final String id;
  final String conversationId;
  final String senderId;
  final String content;
  final DateTime createdAt;

  /// Present on WS "message" events and REST history responses (Go's
  /// Message struct always includes receiverId). On history responses it
  /// may come back as the zero UUID (all zeros) since messages rows don't
  /// store a receiver column — the service layer only fills it in for
  /// freshly-sent messages. Don't rely on it for history; the caller
  /// already knows the other participant from context.
  final String? receiverId;

  const ChatMessage({
    required this.id,
    required this.conversationId,
    required this.senderId,
    required this.content,
    required this.createdAt,
    this.receiverId,
  });

  factory ChatMessage.fromJson(Map<String, dynamic> json) {
    return ChatMessage(
      id: json['id'] as String,
      conversationId: json['conversationId'] as String,
      senderId: json['senderId'] as String,
      content: json['content'] as String,
      createdAt: DateTime.parse(json['createdAt'] as String),
      receiverId: json['receiverId'] as String?,
    );
  }

  /// Whether this message was sent by the given local user — used to
  /// decide message bubble alignment in the UI.
  bool isMine(String currentUserId) => senderId == currentUserId;
}

/// Matches Go's `PublicUser` (GET /api/v1/users) — the contact list shape.
class ChatUser {
  final String id;
  final String email;
  final String? displayName;

  const ChatUser({required this.id, required this.email, this.displayName});

  factory ChatUser.fromJson(Map<String, dynamic> json) {
    return ChatUser(
      id: json['id'] as String,
      email: json['email'] as String,
      displayName: json['displayName'] as String?,
    );
  }

  String get displayLabel =>
      (displayName?.isNotEmpty ?? false) ? displayName! : email;
}

/// Matches Go's flat `ConversationSummary` JSON exactly
/// (GET /api/v1/conversations) — otherUserId/otherEmail/otherDisplayName
/// are siblings, not nested under an `otherUser` object, and lastMessage
/// is just the message text, not a full ChatMessage.
class ConversationSummary {
  final String conversationId;
  final String otherUserId;
  final String otherEmail;
  final String? otherDisplayName;
  final String? lastMessage;
  final DateTime? lastMessageAt;

  const ConversationSummary({
    required this.conversationId,
    required this.otherUserId,
    required this.otherEmail,
    this.otherDisplayName,
    this.lastMessage,
    this.lastMessageAt,
  });

  factory ConversationSummary.fromJson(Map<String, dynamic> json) {
    return ConversationSummary(
      conversationId: json['conversationId'] as String,
      otherUserId: json['otherUserId'] as String,
      otherEmail: json['otherEmail'] as String,
      otherDisplayName: json['otherDisplayName'] as String?,
      lastMessage: json['lastMessage'] as String?,
      lastMessageAt: json['lastMessageAt'] != null
          ? DateTime.parse(json['lastMessageAt'] as String)
          : null,
    );
  }

  /// Convenience for building a ChatUser out of this row's flat fields,
  /// e.g. when navigating into the chat screen.
  ChatUser get otherUser => ChatUser(
    id: otherUserId,
    email: otherEmail,
    displayName: otherDisplayName,
  );

  String get otherDisplayLabel =>
      (otherDisplayName?.isNotEmpty ?? false) ? otherDisplayName! : otherEmail;
}

/// A typing-indicator event pushed over the WebSocket.
class TypingEvent {
  final String senderId;
  final bool isTyping;

  const TypingEvent({required this.senderId, required this.isTyping});

  factory TypingEvent.fromJson(Map<String, dynamic> json) {
    return TypingEvent(
      senderId: json['senderId'] as String,
      isTyping: json['isTyping'] as bool,
    );
  }
}
