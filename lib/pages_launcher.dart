import 'package:flutter/material.dart';

import 'pages_navigation.dart'
    if (dart.library.js_interop) 'pages_navigation.web.dart';

bool _pointsToThisDevice(String hostname) {
  final host = hostname.toLowerCase().replaceFirst(RegExp(r'\.$'), '');
  if (host == 'localhost' ||
      host.endsWith('.localhost') ||
      host == '0.0.0.0' ||
      RegExp(r'^127(?:\.\d{1,3}){3}$').hasMatch(host)) {
    return true;
  }
  if (!host.contains(':')) return false;

  final bytes = Uri.parseIPv6Address(host);
  if (bytes.take(15).every((byte) => byte == 0) && bytes.last <= 1) {
    return true;
  }
  // IPv4-mapped forms refer to the same loopback range.
  return bytes.take(10).every((byte) => byte == 0) &&
      bytes[10] == 255 &&
      bytes[11] == 255 &&
      bytes[12] == 127;
}

class PagesLauncher extends StatefulWidget {
  const PagesLauncher({super.key});

  @override
  State<PagesLauncher> createState() => _PagesLauncherState();
}

class _PagesLauncherState extends State<PagesLauncher> {
  String? _error;

  void _open(String input) {
    final text = input.trim();
    final currentPage = Uri.base;
    final address = parseBrowserAddress(
      text.contains('://') ? text : 'http://$text',
    );
    if (address == null ||
        (address.scheme != 'http' && address.scheme != 'https') ||
        address.host.isEmpty ||
        address.port < 1 ||
        address.port > 65535 ||
        address.userInfo.isNotEmpty ||
        address.hasQuery ||
        address.hasFragment ||
        (address.path.isNotEmpty && address.path != '/') ||
        (address.scheme == currentPage.scheme &&
            address.host == currentPage.host &&
            address.port == currentPage.port)) {
      setState(() => _error = 'Enter the address displayed in Cheese Board.');
      return;
    }
    if (_pointsToThisDevice(address.host)) {
      setState(() {
        _error =
            'This address points to the device you’re using. Choose '
            'Ethernet or Wi-Fi in Cheese Board and use the address it shows.';
      });
      return;
    }
    openCheeseBoard(address);
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('CouchMouse Web Preview')),
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(24),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 420),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(
                    'Open your trackpad',
                    style: Theme.of(context).textTheme.headlineSmall,
                  ),
                  const SizedBox(height: 8),
                  const Text(
                    'Start Cheese Board on your computer. Connect this device '
                    'to the same local network and enter the address shown in Cheese Board.',
                  ),
                  const SizedBox(height: 20),
                  TextField(
                    decoration: InputDecoration(
                      border: const OutlineInputBorder(),
                      labelText: 'Cheese Board address',
                      hintText: 'http://192.168.1.20:8787',
                      errorText: _error,
                      errorMaxLines: 3,
                    ),
                    keyboardType: TextInputType.url,
                    textInputAction: TextInputAction.go,
                    autocorrect: false,
                    onChanged: (value) {
                      if (_error != null) setState(() => _error = null);
                    },
                    onSubmitted: _open,
                    controller: _address,
                  ),
                  const SizedBox(height: 12),
                  FilledButton(
                    onPressed: () => _open(_address.text),
                    child: const Text('Open Cheese Board'),
                  ),
                  const SizedBox(height: 12),
                  const Text(
                    'The trackpad and pairing screen open at your computer’s address.',
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  final _address = TextEditingController();

  @override
  void dispose() {
    _address.dispose();
    super.dispose();
  }
}
