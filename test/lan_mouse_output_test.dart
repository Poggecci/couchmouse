import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:couchmouse/lan_mouse_output.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('a QR code only pairs after approval and is not sent again', () async {
    final board = await _TestBoard.start();
    final output = LanMouseOutput(board.origin);
    addTearDown(output.dispose);

    output.connect(pairingCode: '01234567');
    await board.pairRequested.future.timeout(const Duration(seconds: 3));
    expect(board.codes, ['01234567']);
    expect(output.status, LanStatus.awaitingApproval);
    expect(board.sockets, isEmpty);

    board.approve.complete();
    await _until(() => output.status == LanStatus.ready);
    expect(board.sockets, hasLength(1));

    await board.sockets.first.close();
    await _until(
      () => output.status == LanStatus.ready && board.sockets.length == 2,
    );
    expect(board.codes, ['01234567']);

    board.authorized = false;
    await board.sockets.last.close();
    await _until(() => output.status == LanStatus.pairing);
    expect(output.error, contains('Scan the QR code'));
    expect(board.codes, ['01234567']);
  });

  test(
    'coalesces motion and recovers without replaying stalled input',
    () async {
      final board = await _TestBoard.start();
      board.authorized = true;
      board.acknowledgeInput = false;
      final output = LanMouseOutput(board.origin);
      addTearDown(output.dispose);

      output.connect();
      await _until(() => output.status == LanStatus.ready);
      output.buttons(1);
      for (var i = 0; i < 100; i++) {
        output.move(dx: 1, dy: 2, wheel: 0);
      }
      await _until(() => board.inputs.first.length == 3);
      expect(board.inputs.first, [
        {'type': 'buttons', 'mask': 1},
        {'type': 'move', 'dx': 1, 'dy': 2, 'wheel': 0},
        {'type': 'move', 'dx': 99, 'dy': 198, 'wheel': 0},
      ]);
      await Future<void>.delayed(const Duration(milliseconds: 350));
      expect(output.status, LanStatus.ready);

      for (var i = 0; i < 6; i++) {
        output.move(dx: 1, dy: 0, wheel: 0);
        await Future<void>.delayed(const Duration(milliseconds: 25));
      }
      expect(board.inputs.first, hasLength(4));
      output.buttons(0);
      await _until(() => board.inputs.first.length == 5);
      expect(board.inputs.first.last, {'type': 'buttons', 'mask': 0});

      await _until(
        () => output.status == LanStatus.ready && board.sockets.length == 2,
      );
      expect(board.inputs.last, isEmpty);
      board.acknowledgeInput = true;
      output.move(dx: 27, dy: 0, wheel: 0);
      await _until(() => board.inputs.last.isNotEmpty);
      expect(board.inputs.last.single['dx'], 27);
    },
  );

  test('reports an unavailable input receiver after bounded retries', () async {
    final board = await _TestBoard.start();
    board.authorized = true;
    board.closeBeforeHeartbeat = true;
    final output = LanMouseOutput(board.origin);
    addTearDown(output.dispose);
    var becameReady = false;
    output.addListener(() => becameReady |= output.status == LanStatus.ready);

    output.connect();
    await _until(
      () => output.status == LanStatus.disconnected && output.error != null,
      timeout: const Duration(seconds: 10),
    );
    expect(becameReady, isFalse);
    expect(board.sockets, hasLength(5));
    expect(output.error, contains('Unlock the computer'));
  });
}

Future<void> _until(
  bool Function() predicate, {
  Duration timeout = const Duration(seconds: 6),
}) async {
  final clock = Stopwatch()..start();
  while (!predicate()) {
    if (clock.elapsed > timeout) {
      fail('Timed out waiting for the LAN connection');
    }
    await Future<void>.delayed(const Duration(milliseconds: 10));
  }
}

class _TestBoard {
  _TestBoard(this.server);

  final HttpServer server;
  final approve = Completer<void>();
  final pairRequested = Completer<void>();
  final codes = <String>[];
  final sockets = <WebSocket>[];
  final inputs = <List<Map<String, dynamic>>>[];
  bool authorized = false;
  bool acknowledgeInput = true;
  bool closeBeforeHeartbeat = false;

  Uri get origin => Uri(scheme: 'http', host: '127.0.0.1', port: server.port);

  static Future<_TestBoard> start() async {
    final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    final board = _TestBoard(server);
    server.listen(board.handle);
    addTearDown(() => server.close(force: true));
    return board;
  }

  Future<void> handle(HttpRequest request) async {
    switch (request.uri.path) {
      case '/session':
        request.response.statusCode = authorized ? 204 : 401;
      case '/pair':
        final body = await utf8.decoder.bind(request).join();
        codes.add((jsonDecode(body) as Map<String, dynamic>)['code'] as String);
        if (!pairRequested.isCompleted) pairRequested.complete();
        await approve.future;
        authorized = true;
        request.response.statusCode = 204;
      case '/input':
        final socket = await WebSocketTransformer.upgrade(
          request,
          protocolSelector: (_) => 'cheeseboard.v0',
        );
        sockets.add(socket);
        final received = <Map<String, dynamic>>[];
        inputs.add(received);
        socket.listen((message) {
          final input = jsonDecode(message as String) as Map<String, dynamic>;
          if (input['type'] == 'ping') {
            if (closeBeforeHeartbeat) {
              unawaited(socket.close());
            } else {
              socket.add('pong');
            }
          } else {
            received.add(input);
            if (acknowledgeInput) socket.add('ack');
          }
        });
        return;
    }
    await request.response.close();
  }
}
