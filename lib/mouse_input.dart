import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

abstract interface class MouseOutput {
  void move({required double dx, required double dy, required double wheel});
  void buttons(int mask);
  void release();
}

/// Keeps physical button holds independent from a trackpad tap.
class MouseInput {
  MouseInput(this.output);

  static const left = 1;
  static const right = 2;

  final MouseOutput output;
  int _held = 0;
  Timer? _tap;

  bool isHeld(int button) => _held & button != 0;

  void move({required double dx, required double dy, required double wheel}) =>
      output.move(dx: dx, dy: dy, wheel: wheel);

  void hold(int button, bool pressed) {
    final oldMask = _mask;
    _held = pressed ? _held | button : _held & ~button;
    if (_mask != oldMask) output.buttons(_mask);
  }

  int get _mask => _held | (_tap == null ? 0 : left);

  void tap() {
    if (isHeld(left)) return;
    if (_tap != null) {
      _tap!.cancel();
      _endTap();
    }
    _tap = Timer(const Duration(milliseconds: 15), _endTap);
    output.buttons(_mask);
  }

  void _endTap() {
    final oldMask = _mask;
    _tap = null;
    if (_mask != oldMask) output.buttons(_mask);
  }

  void release() {
    _tap?.cancel();
    _tap = null;
    _held = 0;
    output.release();
  }
}

class AndroidMouseOutput implements MouseOutput {
  static const _channel = MethodChannel('com.example.couchmouse/mouse');
  double _dx = 0;
  double _dy = 0;
  double _wheel = 0;

  @override
  void move({required double dx, required double dy, required double wheel}) {
    _dx += dx;
    _dy += dy;
    _wheel += wheel;
    final x = _dx.truncate();
    final y = _dy.truncate();
    final scroll = _wheel.truncate();
    _dx -= x;
    _dy -= y;
    _wheel -= scroll;
    // The Kotlin pump splits large movement into Bluetooth HID reports.
    if (x != 0 || y != 0 || scroll != 0) {
      _send('move', [x, y, scroll]);
    }
  }

  @override
  void buttons(int mask) => _send('buttons', [mask, false]);

  @override
  void release() {
    _dx = _dy = _wheel = 0;
    _send('buttons', [0, true]);
  }

  void _send(String method, List<Object> arguments) {
    unawaited(
      _channel.invokeMethod<void>(method, arguments).catchError((Object error) {
        if (error is! MissingPluginException) {
          // The platform channel is asynchronous and never blocks a gesture.
          debugPrint('Error dispatching HID mouse event: $error');
        }
      }),
    );
  }
}
