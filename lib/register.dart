import 'package:flutter/material.dart';
import 'package:projects/services/auth/auth_service.dart';
import 'package:projects/services/chat/chat_service.dart';
import 'package:projects/components/my_button.dart';
import 'package:projects/components/my_textfield.dart';

class Register extends StatelessWidget {
  final TextEditingController _emailController = TextEditingController();
  final TextEditingController _pwController = TextEditingController();
  final TextEditingController _confirmController = TextEditingController();

  final void Function()? onTap;

  Register({super.key, required this.onTap});

  void register(BuildContext context) async {
    // FIX: was `AuthService()` — same constructor issue as login_page.dart.
    if (_pwController.text != _confirmController.text) {
      showDialog(
        context: context,
        builder: (context) =>
            AlertDialog(title: Text('Password doesnt match!')),
      );
      return;
    }

    try {
      await AuthService.instance.signUpWithEmailPassword(
        _emailController.text,
        _pwController.text,
      );
      // signUpWithEmailPassword already logs in on success (see
      // auth_service.dart), so a session — and access token — exists now.
      ChatService.instance.connect();
    } catch (e) {
      if (context.mounted) {
        showDialog(
          context: context,
          builder: (context) => AlertDialog(title: Text(e.toString())),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: Theme.of(context).colorScheme.background,
      body: Center(
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              Icons.lock_outline_rounded,
              size: 60,
              color: Theme.of(context).colorScheme.primary,
            ),
            SizedBox(height: 10),
            Text(
              'Lets create an account for you',
              style: TextStyle(
                fontSize: 15.5,
                color: Theme.of(context).colorScheme.inversePrimary,
              ),
            ),
            SizedBox(height: 10),
            MyTextfield(
              hintText: "Email",
              obscureText: false,
              controller: _emailController,
            ),
            SizedBox(height: 10),
            MyTextfield(
              hintText: "Password",
              obscureText: true,
              controller: _pwController,
            ),
            SizedBox(height: 10),
            MyTextfield(
              hintText: "Confirm Password",
              obscureText: true,
              controller: _confirmController,
            ),
            SizedBox(height: 25),
            MyButton(text: "Register", onTap: () => register(context)),
            SizedBox(height: 10),
            Row(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                Text("Already a member?"),
                SizedBox(width: 5),
                GestureDetector(
                  onTap: onTap,
                  child: Text(
                    "Login",
                    style: TextStyle(fontWeight: FontWeight.bold),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
