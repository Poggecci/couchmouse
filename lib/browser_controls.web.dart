import 'dart:async';
import 'dart:js_interop';
import 'dart:js_interop_unsafe';
import 'dart:typed_data';

import 'package:web/web.dart' as web;

import 'gamepad_state.dart';

bool get browserSecure => web.window.isSecureContext;

String? takePairingCode() {
  final address = Uri.base;
  final parameters = Map.of(address.queryParametersAll);
  final codes = parameters.remove('pair');
  if (codes == null) return null;
  final clean = Uri(
    path: address.path,
    queryParameters: parameters.isEmpty ? null : parameters,
    fragment: address.hasFragment ? address.fragment : null,
  );
  web.window.history.replaceState(null, '', clean.toString());
  return codes.length == 1 && RegExp(r'^\d{8}$').hasMatch(codes.single)
      ? codes.single
      : null;
}

bool get browserUsesIOSKeyboard {
  final navigator = web.window.navigator;
  return RegExp(r'iPhone|iPad|iPod').hasMatch(navigator.userAgent) ||
      (navigator.platform == 'MacIntel' && navigator.maxTouchPoints > 1);
}

String? get browserGamepadIssue {
  if (!browserSecure) {
    return 'Gamepad mode is unavailable over LAN HTTP.';
  }
  if (!web.window.navigator.has('getGamepads')) {
    return 'This browser does not expose physical controllers.';
  }
  return null;
}

({String name, GamepadSnapshot snapshot})? readBrowserGamepad() {
  try {
    for (final pad in web.window.navigator.getGamepads().toDart) {
      if (pad == null || !pad.connected || pad.mapping != 'standard') continue;
      final axes = pad.axes.toDart;
      final buttons = pad.buttons.toDart;
      bool pressed(int index) =>
          index < buttons.length && buttons[index].pressed;
      double axis(int index) =>
          index < axes.length ? axes[index].toDartDouble : 0;
      double trigger(int index) =>
          index < buttons.length ? buttons[index].value : 0;

      const mapping = <int, int>{
        0: GamepadButtons.a,
        1: GamepadButtons.b,
        2: GamepadButtons.x,
        3: GamepadButtons.y,
        4: GamepadButtons.l1,
        5: GamepadButtons.r1,
        6: GamepadButtons.l2,
        7: GamepadButtons.r2,
        8: GamepadButtons.select,
        9: GamepadButtons.start,
        10: GamepadButtons.l3,
        11: GamepadButtons.r3,
        16: GamepadButtons.mode,
      };
      var mask = 0;
      for (final entry in mapping.entries) {
        if (pressed(entry.key)) mask |= 1 << entry.value;
      }
      final direction = (
        (pressed(15) ? 1 : 0) - (pressed(14) ? 1 : 0),
        (pressed(13) ? 1 : 0) - (pressed(12) ? 1 : 0),
      );
      final hat = switch (direction) {
        (0, -1) => GamepadHat.up,
        (1, -1) => GamepadHat.upRight,
        (1, 0) => GamepadHat.right,
        (1, 1) => GamepadHat.downRight,
        (0, 1) => GamepadHat.down,
        (-1, 1) => GamepadHat.downLeft,
        (-1, 0) => GamepadHat.left,
        (-1, -1) => GamepadHat.upLeft,
        _ => GamepadHat.centered,
      };
      return (
        name: pad.id.isEmpty ? 'Gamepad' : pad.id,
        snapshot: GamepadSnapshot(
          buttons: mask,
          hat: hat,
          leftX: axis(0),
          leftY: axis(1),
          rightX: axis(2),
          rightY: axis(3),
          leftTrigger: trigger(6),
          rightTrigger: trigger(7),
        ),
      );
    }
  } catch (_) {
    // The browser or permissions policy can deny access to controllers.
  }
  return null;
}

bool saveBrowserBackup(Uint8List bytes) {
  final blob = web.Blob([bytes.toJS].toJS);
  final url = web.URL.createObjectURL(blob);
  final link = web.HTMLAnchorElement()
    ..href = url
    ..download = 'CouchMouse-settings.pb';
  web.document.body?.append(link);
  link.click();
  link.remove();
  Timer(const Duration(seconds: 1), () => web.URL.revokeObjectURL(url));
  return true;
}

Future<Uint8List?> openBrowserBackup() async {
  final selection = Completer<web.File?>();
  final picker = web.HTMLInputElement()
    ..type = 'file'
    ..accept = '.pb,application/octet-stream'
    ..style.display = 'none';
  picker.onchange = ((web.Event _) {
    selection.complete(picker.files?.item(0));
  }).toJS;
  picker.oncancel = ((web.Event _) {
    selection.complete(null);
  }).toJS;
  web.document.body?.append(picker);
  try {
    picker.click();
    final file = await selection.future;
    if (file == null) return null;
    if (file.size > 4 * 1024 * 1024) {
      throw const FormatException('Settings backup exceeds 4 MB.');
    }
    return (await file.arrayBuffer().toDart).toDart.asUint8List();
  } finally {
    picker.remove();
  }
}
