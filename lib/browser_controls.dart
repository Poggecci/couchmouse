import 'dart:typed_data';

import 'gamepad_state.dart';

bool get browserSecure => false;
String? takePairingCode() => null;
bool get browserUsesIOSKeyboard => false;
String? get browserGamepadIssue => null;
({String name, GamepadSnapshot snapshot})? readBrowserGamepad() => null;
bool saveBrowserBackup(Uint8List bytes) => false;
Future<Uint8List?> openBrowserBackup() async => null;
