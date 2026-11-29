import 'package:couchmouse/pages_launcher.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets('phone preview explains why desktop-only addresses fail', (
    tester,
  ) async {
    await tester.pumpWidget(const MaterialApp(home: PagesLauncher()));

    for (final address in [
      'http://127.0.0.1:8787',
      '127.2.3.4:8787',
      'localhost.:8787',
      'http://[::1]:8787',
      'http://[::ffff:7f00:1]:8787',
      '0.0.0.0:8787',
    ]) {
      await tester.enterText(find.byType(TextField), address);
      await tester.tap(find.text('Open Cheese Board'));
      await tester.pump();

      expect(
        find.textContaining('points to the device you’re using'),
        findsOneWidget,
        reason: address,
      );
    }
  });
}
