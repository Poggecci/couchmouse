import 'package:couchmouse/mouse_input.dart';
import 'package:couchmouse/widgets/scroll_wheel.dart';
import 'package:couchmouse/widgets/trackpad.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

import 'connected_home_screen.dart';

void main() {
  const channel = MethodChannel('com.example.couchmouse/mouse');

  testWidgets('Android forwards ordered motion, clicks and forced release', (
    tester,
  ) async {
    final calls = <MethodCall>[];
    final messenger = tester.binding.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(channel, (call) async {
      calls.add(call);
      return null;
    });
    addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
    final mouse = MouseInput(AndroidMouseOutput());

    mouse.move(dx: 0.5, dy: -0.5, wheel: 0.5);
    expect(calls, isEmpty);
    mouse.move(dx: 240.5, dy: -0.5, wheel: 0.5);
    mouse.hold(MouseInput.right, true);
    mouse.tap();
    mouse.move(dx: 10, dy: 0, wheel: 0);
    await tester.pump(const Duration(milliseconds: 15));
    mouse.hold(MouseInput.right, false);
    mouse.hold(MouseInput.left, true);
    mouse.hold(MouseInput.right, true);
    mouse.hold(MouseInput.left, false);
    mouse.release();
    expect(calls.map((call) => [call.method, call.arguments]), [
      [
        'move',
        [241, -1, 1],
      ],
      [
        'buttons',
        [2, false],
      ],
      [
        'buttons',
        [3, false],
      ],
      [
        'move',
        [10, 0, 0],
      ],
      [
        'buttons',
        [2, false],
      ],
      [
        'buttons',
        [0, false],
      ],
      [
        'buttons',
        [1, false],
      ],
      [
        'buttons',
        [3, false],
      ],
      [
        'buttons',
        [2, false],
      ],
      [
        'buttons',
        [0, true],
      ],
    ]);
  });

  testWidgets('release cancels an outstanding tap before a new session', (
    tester,
  ) async {
    final output = _RecordingMouse();
    final mouse = MouseInput(output);
    mouse.tap();
    mouse.release();
    mouse.hold(MouseInput.left, true);
    await tester.pump(const Duration(milliseconds: 30));
    expect(output.masks, [1, 0, 1]);
  });

  testWidgets(
    'Android trackpad and wheel gestures still reach the HID channel',
    (tester) async {
      final calls = <MethodCall>[];
      final messenger = tester.binding.defaultBinaryMessenger;
      messenger.setMockMethodCallHandler(channel, (call) async {
        calls.add(call);
        return null;
      });
      addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
      await pumpConnectedHomeScreen(tester, size: const Size(480, 844));
      await tester.pumpAndSettle();

      final trackpad = find.byType(Trackpad);
      await tester.tap(trackpad);
      await tester.pump(const Duration(milliseconds: 20));
      expect(
        calls.map((call) => call.arguments),
        containsAllInOrder([
          [1, false],
          [0, false],
        ]),
      );

      calls.clear();
      final left = await tester.startGesture(
        tester.getCenter(find.text('LEFT CLICK')),
      );
      await tester.pump(const Duration(milliseconds: 120));
      await tester.timedDrag(
        trackpad,
        const Offset(40, 12),
        const Duration(milliseconds: 80),
      );
      await left.up();
      final press = calls.indexWhere(
        (call) => call.method == 'buttons' && call.arguments[0] == 1,
      );
      final move = calls.indexWhere((call) => call.method == 'move');
      final release = calls.indexWhere(
        (call) => call.method == 'buttons' && call.arguments[0] == 0,
      );
      expect(press, greaterThanOrEqualTo(0));
      expect(move, greaterThan(press));
      expect(release, greaterThan(move));

      calls.clear();
      await tester.timedDrag(
        find.byType(ScrollWheel),
        const Offset(0, -80),
        const Duration(milliseconds: 200),
      );
      expect(
        calls.any((call) => call.method == 'move' && call.arguments[2] > 0),
        isTrue,
      );
    },
  );
}

class _RecordingMouse implements MouseOutput {
  final masks = <int>[];

  @override
  void buttons(int mask) => masks.add(mask);

  @override
  void move({required double dx, required double dy, required double wheel}) {}

  @override
  void release() => masks.add(0);
}
