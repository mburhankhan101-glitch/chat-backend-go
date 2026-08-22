import 'package:flutter/material.dart';
import 'package:projects/components/my_drawer.dart';
import 'package:projects/services/auth/auth_service.dart';
import 'package:projects/services/chat/chat_page.dart';
import 'package:projects/services/chat/chat_service.dart';
import 'package:projects/components/user_tile.dart';
import 'package:projects/models/message.dart'; // Added to access ChatUser

class HomePage extends StatelessWidget {
  HomePage({super.key});

  // Accessing the singletons
  final ChatService _chatService = ChatService.instance;
  final AuthService _authService = AuthService.instance;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: Theme.of(context).colorScheme.background,
      appBar: AppBar(
        title: Center(
          child: Text(
            'Home',
            style: TextStyle(
              color: Theme.of(context).colorScheme.primary,
              fontWeight: FontWeight.bold,
            ),
          ),
        ),
        backgroundColor: Colors.transparent,
        foregroundColor: Colors.grey,
        elevation: 0,
      ),
      drawer: const MyDrawer(),
      body: _buildUserList(),
    );
  }

  Widget _buildUserList() {
    return FutureBuilder<List<ChatUser>>(
      future: _chatService.getUsers(),
      builder: (context, snapshot) {
        if (snapshot.hasError) {
          return const Center(child: Text('Error loading users'));
        }
        if (snapshot.connectionState == ConnectionState.waiting) {
          return const Center(child: CircularProgressIndicator());
        }
        if (!snapshot.hasData || snapshot.data!.isEmpty) {
          return const Center(child: Text('No users found.'));
        }

        return ListView(
          children: snapshot.data!
              .map<Widget>((userData) => _buildUserListItem(userData, context))
              .toList(),
        );
      },
    );
  }

  Widget _buildUserListItem(ChatUser userData, BuildContext context) {
    if (userData.email != _authService.getCurrentUser()?.email) {
      return UserTile(
        text: userData
            .displayLabel, // Utilizing the displayLabel getter from your model
        onTap: () {
          Navigator.push(
            context,
            MaterialPageRoute(
              builder: (context) => ChatPage(
                recieverEmail: userData.email,
                recieverID: userData.id,
              ),
            ),
          );
        },
      );
    } else {
      return Container();
    }
  }
}
