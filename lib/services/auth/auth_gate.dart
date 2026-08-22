import 'package:flutter/material.dart';
import 'package:projects/services/auth/login_register.dart';
import 'package:projects/services/auth/auth_service.dart';
import 'package:projects/services/chat/chat_service.dart';
import 'package:projects/home_page.dart';

class AuthGate extends StatefulWidget {
  const AuthGate({super.key});

  @override
  State<AuthGate> createState() => _AuthGateState();
}

class _AuthGateState extends State<AuthGate> {
  bool _checkingSession = true;

  @override
  void initState() {
    super.initState();
    _restoreSession();
    // Rebuild this widget whenever sign-in/sign-out happens anywhere.
    AuthService.instance.addListener(_onAuthChanged);
  }

  @override
  void dispose() {
    AuthService.instance.removeListener(_onAuthChanged);
    super.dispose();
  }

  void _onAuthChanged() {
    if (mounted) setState(() {});
  }

  Future<void> _restoreSession() async {
    final user = await AuthService.instance.tryRestoreSession();
    if (user != null) {
      // Cold start with a still-valid refresh token — reconnect chat here,
      // since login_page.dart / register.dart only fire connect() on their
      // own explicit sign-in/sign-up paths, not on this silent-restore path.
      ChatService.instance.connect();
    }
    if (mounted) setState(() => _checkingSession = false);
  }

  @override
  Widget build(BuildContext context) {
    if (_checkingSession) {
      return const Scaffold(body: Center(child: CircularProgressIndicator()));
    }

    final isLoggedIn = AuthService.instance.getCurrentUser() != null;
    return isLoggedIn ? HomePage() : const LoginOrRegister();
  }
}
