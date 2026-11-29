import 'dart:async';
import 'dart:collection';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:http/http.dart' as http;
import 'package:web_socket_channel/web_socket_channel.dart';

import 'mouse_input.dart';

enum LanStatus { disconnected, connecting, pairing, awaitingApproval, ready }

class LanMouseOutput extends ChangeNotifier implements MouseOutput {
  LanMouseOutput(this.origin);

  static const _protocol = 'cheeseboard.v0';
  static const _heartbeatInterval = Duration(milliseconds: 250);
  static const _maxInputAge = Duration(milliseconds: 250);
  final Uri origin;
  final _http = http.Client();
  final _clock = Stopwatch()..start();
  final _pendingInput = Queue<Duration>();
  WebSocketChannel? _socket;
  StreamSubscription<dynamic>? _subscription;
  Timer? _heartbeat;
  int _generation = 0;
  LanStatus status = LanStatus.disconnected;
  String? error;

  Future<void> connect() async {
    final generation = ++_generation;
    _update(LanStatus.connecting);
    try {
      final result = await _http
          .get(origin.resolve('/session'))
          .timeout(const Duration(seconds: 5));
      if (generation != _generation) return;
      if (result.statusCode == 401) {
        _update(LanStatus.pairing);
        return;
      }
      if (result.statusCode != 204) throw StateError('Session check failed');
      await _openSocket(generation);
    } catch (_) {
      if (generation == _generation) {
        disconnect('Could not reach Cheese Board. Check that it is running.');
      }
    }
  }

  Future<void> pair(String code) async {
    if (status != LanStatus.pairing) return;
    final generation = ++_generation;
    _update(LanStatus.awaitingApproval);
    try {
      final result = await _http
          .post(
            origin.resolve('/pair'),
            headers: {'Content-Type': 'application/json'},
            body: jsonEncode({'code': code}),
          )
          .timeout(const Duration(seconds: 35));
      if (generation != _generation) return;
      if (result.statusCode != 204) {
        _update(
          LanStatus.pairing,
          result.statusCode == 403
              ? 'Pairing code expired, was rejected, or does not match.'
              : 'Pairing did not complete. Open a new code on Cheese Board.',
        );
        return;
      }
      await _openSocket(generation);
    } catch (_) {
      if (generation == _generation) {
        disconnect('Could not pair with Cheese Board.');
      }
    }
  }

  Future<void> _openSocket(int generation) async {
    _update(LanStatus.connecting);
    final endpoint = origin
        .resolve('/input')
        .replace(scheme: origin.scheme == 'https' ? 'wss' : 'ws');
    final socket = WebSocketChannel.connect(endpoint, protocols: [_protocol]);
    _socket = socket;
    await socket.ready.timeout(const Duration(seconds: 5));
    if (generation != _generation) return;
    if (socket.protocol != _protocol) throw StateError('Unexpected protocol');
    _subscription = socket.stream.listen(
      (message) {
        if (generation != _generation) return;
        if (message == 'ack' && _pendingInput.isNotEmpty) {
          _pendingInput.removeFirst();
        }
      },
      onDone: () {
        if (generation == _generation) disconnect('Cheese Board disconnected.');
      },
      onError: (Object _) {
        if (generation == _generation) disconnect('The connection was lost.');
      },
    );
    _update(LanStatus.ready);
    _heartbeat = Timer.periodic(_heartbeatInterval, (_) {
      if (_canSend()) _send({'type': 'ping'});
    });
    _send({'type': 'ping'});
  }

  @override
  void move({required double dx, required double dy, required double wheel}) {
    if (dx == 0 && dy == 0 && wheel == 0) return;
    _input({
      'type': 'move',
      'dx': dx.clamp(-4096, 4096),
      'dy': dy.clamp(-4096, 4096),
      'wheel': wheel.clamp(-256, 256),
    });
  }

  @override
  void buttons(int mask) => _input({'type': 'buttons', 'mask': mask});

  @override
  void release() => buttons(0);

  void _input(Map<String, Object> message) {
    if (!_canSend()) return;
    _pendingInput.addLast(_clock.elapsed);
    _send(message);
  }

  bool _canSend() {
    if (status != LanStatus.ready) return false;
    if (_pendingInput.length >= 64 ||
        (_pendingInput.isNotEmpty &&
            _clock.elapsed - _pendingInput.first > _maxInputAge)) {
      disconnect('The connection is too slow. Reconnect to continue.');
      return false;
    }
    return true;
  }

  void _send(Map<String, Object> message) =>
      _socket!.sink.add(jsonEncode(message));

  void disconnect([String? message]) {
    _close();
    _update(LanStatus.disconnected, message);
  }

  void _close() {
    ++_generation;
    _heartbeat?.cancel();
    _heartbeat = null;
    final subscription = _subscription;
    _subscription = null;
    if (subscription != null) unawaited(subscription.cancel());
    final socket = _socket;
    _socket = null;
    if (socket != null) {
      unawaited(socket.sink.close().then<void>((_) {}, onError: (Object _) {}));
    }
    _pendingInput.clear();
  }

  void _update(LanStatus next, [String? message]) {
    status = next;
    error = message;
    notifyListeners();
  }

  @override
  void dispose() {
    _close();
    _http.close();
    super.dispose();
  }
}
