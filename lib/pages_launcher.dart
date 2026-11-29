import 'package:flutter/material.dart';

import 'pages_navigation.dart'
    if (dart.library.js_interop) 'pages_navigation.web.dart';
import 'widgets/web_connection_panel.dart';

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
      appBar: AppBar(title: const Text('CouchMouse')),
      body: SafeArea(
        child: WebConnectionPanel(
          title: 'Connect to your computer',
          description:
              'Start Cheese Board on your computer and enter the address it '
              'shows. Keep your phone and computer on the same network.',
          children: [
            const SizedBox(height: 20),
            TextField(
              decoration: InputDecoration(
                border: const OutlineInputBorder(),
                labelText: 'Cheese Board address',
                hintText: '192.168.1.20:8787',
                errorText: _error,
                errorMaxLines: 4,
              ),
              keyboardType: TextInputType.url,
              textInputAction: TextInputAction.go,
              autocorrect: false,
              onChanged: (_) {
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
            Text(
              'The trackpad opens at your computer’s address.',
              style: Theme.of(context).textTheme.bodySmall,
            ),
          ],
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
