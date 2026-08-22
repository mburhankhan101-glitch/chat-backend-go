import 'dart:async';
import 'package:flutter/material.dart';
import 'package:projects/components/chat_bubble.dart';
import 'package:projects/components/my_textfield.dart';
import 'package:projects/services/auth/auth_service.dart';
import 'package:projects/services/chat/chat_service.dart';
import 'package:projects/models/message.dart';

class ChatPage extends StatefulWidget {
  final String recieverEmail;
  final String recieverID;

  const ChatPage({
    super.key,
    required this.recieverEmail,
    required this.recieverID,
  });

  @override
  State<ChatPage> createState() => _ChatPageState();
}

class _ChatPageState extends State<ChatPage> {
  final TextEditingController _messageController = TextEditingController();
  final AuthService _authService = AuthService.instance;
  final ChatService _chatService = ChatService.instance;

  FocusNode myFocusNode = FocusNode();
  final ScrollController _scrollController = ScrollController();

  List<ChatMessage> _messages = [];
  StreamSubscription? _wsSubscription;
  bool _isLoading = true;

  @override
  void initState() {
    super.initState();
    myFocusNode.addListener(() {
      if (myFocusNode.hasFocus) {
        Future.delayed(const Duration(milliseconds: 500), () => scrollDown());
      }
    });

    _loadHistory();

    // Listen to real-time WebSocket messages
    _wsSubscription = _chatService.messages.listen((message) {
      // Check if the incoming message belongs to this specific conversation
      if (message.senderId == widget.recieverID ||
          message.receiverId == widget.recieverID) {
        setState(() {
          _messages.add(message);
        });
        Future.delayed(const Duration(milliseconds: 100), () => scrollDown());
      }
    });
  }

  Future<void> _loadHistory() async {
    try {
      final history = await _chatService.getMessages(widget.recieverID);
      setState(() {
        // Reverse because the Go backend orders newest-first for pagination
        _messages = history.reversed.toList();
        _isLoading = false;
      });
      Future.delayed(const Duration(milliseconds: 500), () => scrollDown());
    } catch (e) {
      setState(() => _isLoading = false);
    }
  }

  @override
  void dispose() {
    myFocusNode.dispose();
    _messageController.dispose();
    _scrollController.dispose();
    _wsSubscription?.cancel();
    super.dispose();
  }

  void scrollDown() {
    if (_scrollController.hasClients) {
      _scrollController.animateTo(
        _scrollController.position.maxScrollExtent,
        duration: const Duration(milliseconds: 300),
        curve: Curves.fastOutSlowIn,
      );
    }
  }

  void sendMessage() async {
    if (_messageController.text.isNotEmpty) {
      _chatService.sendMessage(
        receiverId: widget.recieverID,
        content: _messageController.text,
      );
      _messageController.clear();
    }
    scrollDown();
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: Text(
          widget.recieverEmail,
          style: const TextStyle(
            color: Colors.grey,
            fontWeight: FontWeight.bold,
          ),
        ),
        backgroundColor: Colors.transparent,
        foregroundColor: Colors.grey,
        elevation: 0,
      ),
      body: Column(
        children: [
          Expanded(child: _buildMessageList()),
          _buildUserInput(context),
        ],
      ),
    );
  }

  Widget _buildMessageList() {
    if (_isLoading) {
      return const Center(child: CircularProgressIndicator());
    }
    if (_messages.isEmpty) {
      return const Center(child: Text('No messages yet.'));
    }

    return ListView.builder(
      controller: _scrollController,
      itemCount: _messages.length,
      itemBuilder: (context, index) {
        return _buildMessageItem(_messages[index]);
      },
    );
  }

  Widget _buildMessageItem(ChatMessage message) {
    final currentUser = _authService.getCurrentUser();
    bool isCurrentUser = message.isMine(currentUser!.id);
    var alignment = isCurrentUser
        ? Alignment.centerRight
        : Alignment.centerLeft;

    return Container(
      alignment: alignment,
      child: Column(
        crossAxisAlignment: isCurrentUser
            ? CrossAxisAlignment.end
            : CrossAxisAlignment.start,
        children: [
          ChatBubble(message: message.content, isCurrentUser: isCurrentUser),
        ],
      ),
    );
  }

  Widget _buildUserInput(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 30.0),
      child: Row(
        children: [
          Expanded(
            child: MyTextfield(
              controller: _messageController,
              hintText: "Type a message..",
              obscureText: false,
              focusNode: myFocusNode,
            ),
          ),
          Container(
            decoration: const BoxDecoration(
              color: Colors.green,
              shape: BoxShape.circle,
            ),
            margin: const EdgeInsets.only(right: 25.0),
            child: IconButton(
              onPressed: sendMessage,
              icon: Icon(
                Icons.arrow_upward_rounded,
                color: Theme.of(context).colorScheme.tertiary,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
