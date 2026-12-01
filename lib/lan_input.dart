import 'dart:async';
import 'dart:collection';
import 'dart:convert';
import 'dart:math';

import 'package:flutter/foundation.dart';
import 'package:http/http.dart' as http;
import 'package:web_socket_channel/web_socket_channel.dart';

import 'gamepad_state.dart';
import 'mouse_input.dart';

enum LanStatus {
  disconnected,
  connecting,
  pairing,
  awaitingApproval,
  ready,
  reconnecting,
}

class LanInput extends ChangeNotifier implements MouseOutput {
  LanInput(this.origin);

  static const _protocol = 'cheeseboard.v0';
  static const _heartbeatInterval = Duration(milliseconds: 250);
  static const _stallTimeout = Duration(seconds: 2);
  // Match the Android HID sender's default report cadence.
  static const _motionInterval = Duration(milliseconds: 8);
  static const _maxMotionAge = Duration(milliseconds: 150);
  static const _retryDelays = [
    Duration(milliseconds: 250),
    Duration(milliseconds: 750),
    Duration(milliseconds: 1500),
    Duration(seconds: 3),
  ];
  // Allow a 125 Hz stream to keep moving through a 40 ms acknowledgment RTT.
  static const _motionWindow = 8;
  static const _inputLimit = 32;
  static const _pairingWords = [
    'acorn',
    'amber',
    'apple',
    'atlas',
    'basil',
    'beach',
    'birch',
    'bloom',
    'cedar',
    'chess',
    'cider',
    'cloud',
    'coral',
    'crane',
    'creek',
    'daisy',
    'dawn',
    'delta',
    'drift',
    'dune',
    'elm',
    'ember',
    'fern',
    'finch',
    'frost',
    'globe',
    'grove',
    'harbor',
    'hazel',
    'honey',
    'indigo',
    'iris',
    'jade',
    'jasmine',
    'juniper',
    'kite',
    'lake',
    'lemon',
    'linen',
    'lotus',
    'maple',
    'meadow',
    'mint',
    'moon',
    'moss',
    'nectar',
    'oak',
    'olive',
    'orbit',
    'otter',
    'pearl',
    'pine',
    'plum',
    'quartz',
    'reed',
    'ridge',
    'river',
    'robin',
    'sage',
    'sail',
    'spruce',
    'stone',
    'tulip',
    'willow',
  ];

  final Uri origin;
  final _http = http.Client();
  final _clock = Stopwatch()..start();
  final _pendingInput = Queue<({Duration sent, Completer<bool>? result})>();
  final _queuedGamepad = Queue<GamepadSnapshot>();
  WebSocketChannel? _socket;
  StreamSubscription<dynamic>? _subscription;
  Timer? _heartbeat;
  Timer? _retry;
  Timer? _motionTimer;
  int _generation = 0;
  Duration _lastReply = Duration.zero;
  Duration? _lastMotionSent;
  Duration? _motionSince;
  double _dx = 0;
  double _dy = 0;
  double _wheel = 0;
  LanStatus status = LanStatus.disconnected;
  String? error;
  String? _pairingPhrase;
  String? get pairingPhrase => _pairingPhrase;
  bool supportsGamepad = false;

  void connect({String? pairingCode}) {
    _resetConnection();
    _update(LanStatus.connecting);
    unawaited(_connect(_generation, pairingCode: pairingCode));
  }

  Future<void> _connect(
    int generation, {
    String? pairingCode,
    int attempt = 0,
  }) async {
    var reachedBoard = false;
    try {
      final result = await _http
          .get(origin.resolve('/session'))
          .timeout(const Duration(seconds: 3));
      if (generation != _generation) return;
      if (result.statusCode == 401) {
        if (pairingCode == null) {
          _update(
            LanStatus.pairing,
            status == LanStatus.reconnecting
                ? 'This pairing ended. Scan the QR code in Cheese Board to pair again.'
                : null,
          );
        } else {
          await _pair(pairingCode, generation);
        }
        return;
      }
      if (result.statusCode != 204) throw StateError('Session check failed');
      reachedBoard = true;
      supportsGamepad = result.headers['x-cheese-board-gamepad'] == 'xinput';
      await _openSocket(generation);
    } catch (_) {
      if (generation != _generation) return;
      _closeSocket();
      if (attempt == _retryDelays.length) {
        _update(
          LanStatus.disconnected,
          reachedBoard
              ? 'Cheese Board answered, but the trackpad could not connect. '
                    'Unlock the computer, close other CouchMouse tabs, and tap Retry.'
              : 'Could not reach Cheese Board. Check that it is running and both '
                    'devices are on the same network, then tap Retry.',
        );
        return;
      }
      _update(LanStatus.reconnecting);
      _retry = Timer(_retryDelays[attempt], () {
        unawaited(
          _connect(generation, pairingCode: pairingCode, attempt: attempt + 1),
        );
      });
    }
  }

  Future<void> pair(String code) async {
    if (status != LanStatus.pairing) return;
    await _pair(code, _generation);
  }

  Future<void> _pair(String code, int generation) async {
    try {
      final random = Random.secure();
      final phrase = List.generate(
        3,
        (_) => _pairingWords[random.nextInt(_pairingWords.length)],
      ).join(' ');
      _pairingPhrase = phrase;
      _update(LanStatus.awaitingApproval);
      final result = await _http
          .post(
            origin.resolve('/pair'),
            headers: {'Content-Type': 'application/json'},
            body: jsonEncode({'code': code, 'phrase': phrase}),
          )
          .timeout(const Duration(seconds: 35));
      if (generation != _generation) return;
      if (result.statusCode == 204) {
        connect();
      } else {
        _update(
          LanStatus.pairing,
          result.statusCode == 408
              ? 'Approval timed out. Scan the current QR code in Cheese Board.'
              : 'Pairing was declined or the code expired. Scan the current QR '
                    'code in Cheese Board.',
        );
      }
    } catch (_) {
      if (generation == _generation) {
        _update(
          LanStatus.pairing,
          'Pairing was interrupted. Scan the current QR code in Cheese Board.',
        );
      }
    }
  }

  Future<void> _openSocket(int generation) async {
    final endpoint = origin.resolve('/input').replace(scheme: 'ws');
    final socket = WebSocketChannel.connect(endpoint, protocols: [_protocol]);
    _socket = socket;
    await socket.ready.timeout(const Duration(seconds: 3));
    if (generation != _generation) return;
    if (socket.protocol != _protocol) throw StateError('Unexpected protocol');
    final firstPong = Completer<void>();
    void disconnected() {
      if (!firstPong.isCompleted) {
        firstPong.completeError(StateError('Input session closed before pong'));
      } else if (status == LanStatus.ready) {
        _recover(generation);
      }
    }

    _subscription = socket.stream.listen(
      (message) {
        if (generation != _generation) return;
        if (message == 'pong' && !firstPong.isCompleted) firstPong.complete();
        final gamepadUnavailable = message == 'gamepad-unavailable';
        final acknowledged = message == 'ack';
        final rejected = gamepadUnavailable || message == 'text-unavailable';
        if (acknowledged || message == 'pong' || rejected) {
          _lastReply = _clock.elapsed;
        }
        if ((acknowledged || rejected) && _pendingInput.isNotEmpty) {
          _pendingInput.removeFirst().result?.complete(acknowledged);
          if (gamepadUnavailable) {
            supportsGamepad = false;
            _queuedGamepad.clear();
            notifyListeners();
          }
          _scheduleMotion();
          _flushGamepad();
        }
      },
      onDone: disconnected,
      onError: (Object _) => disconnected(),
    );
    _send({'type': 'ping'});
    await firstPong.future.timeout(_stallTimeout);
    if (generation != _generation) return;
    _lastReply = _clock.elapsed;
    _heartbeat = Timer.periodic(_heartbeatInterval, (_) {
      final now = _clock.elapsed;
      if (now - _lastReply >= _stallTimeout ||
          (_pendingInput.isNotEmpty &&
              now - _pendingInput.first.sent >= _stallTimeout)) {
        _recover(generation);
      } else {
        _send({'type': 'ping'});
      }
    });
    _update(LanStatus.ready);
  }

  void _recover(int generation) {
    if (generation != _generation) return;
    _resetConnection();
    final next = _generation;
    _update(LanStatus.reconnecting);
    // Give the receiver time to finish closing the old input session.
    _retry = Timer(_retryDelays.first, () => unawaited(_connect(next)));
  }

  @override
  void move({required double dx, required double dy, required double wheel}) {
    if (status != LanStatus.ready || (dx == 0 && dy == 0 && wheel == 0)) return;
    final now = _clock.elapsed;
    if (_motionSince case final since? when now - since > _maxMotionAge) {
      _clearMotion();
    }
    _motionSince ??= now;
    _dx += dx;
    _dy += dy;
    _wheel += wheel;
    _scheduleMotion();
  }

  void _scheduleMotion() {
    if (_motionSince == null ||
        _motionTimer != null ||
        _pendingInput.length >= _motionWindow) {
      return;
    }
    final last = _lastMotionSent;
    final remaining = last == null
        ? Duration.zero
        : _motionInterval - (_clock.elapsed - last);
    if (remaining <= Duration.zero) {
      _flushMotion();
    } else {
      _motionTimer = Timer(remaining, _flushMotion);
    }
  }

  void _flushMotion({bool beforeButtons = false}) {
    _motionTimer?.cancel();
    _motionTimer = null;
    final since = _motionSince;
    if (since == null ||
        (!beforeButtons && _pendingInput.length >= _motionWindow)) {
      return;
    }
    if (_clock.elapsed - since <= _maxMotionAge &&
        (_dx != 0 || _dy != 0 || _wheel != 0)) {
      // Reserve space for both the final motion report and the button state.
      if (beforeButtons && _pendingInput.length >= _inputLimit - 1) {
        _recover(_generation);
        return;
      }
      _lastMotionSent = _clock.elapsed;
      _input({
        'type': 'move',
        'dx': _dx.clamp(-4096, 4096),
        'dy': _dy.clamp(-4096, 4096),
        'wheel': _wheel.clamp(-256, 256),
      });
    }
    _clearMotion();
  }

  @override
  void buttons(int mask) {
    if (status != LanStatus.ready) return;
    // Buffered movement belongs to the previous button state.
    _flushMotion(beforeButtons: true);
    if (status == LanStatus.ready) _input({'type': 'buttons', 'mask': mask});
  }

  @override
  void release() {
    _clearMotion();
    buttons(0);
  }

  Future<bool> keyboard(List<int> keys) =>
      _confirmed({'type': 'keyboard', 'keys': keys});

  Future<bool> text(String value) =>
      _confirmed({'type': 'text', 'text': value});

  void gamepad(GamepadSnapshot snapshot) {
    if (status != LanStatus.ready || !supportsGamepad) return;
    if (_queuedGamepad.isNotEmpty) {
      final last = _queuedGamepad.last;
      if (last.buttons == snapshot.buttons && last.hat == snapshot.hat) {
        _queuedGamepad.removeLast();
      } else if (_queuedGamepad.length >= _inputLimit) {
        _recover(_generation);
        return;
      }
    }
    _queuedGamepad.addLast(snapshot);
    _flushGamepad();
  }

  void stopGamepad() {
    _queuedGamepad.clear();
    if (status == LanStatus.ready && supportsGamepad) {
      _input({'type': 'gamepad-stop'});
    }
  }

  void _flushGamepad() {
    if (_queuedGamepad.isEmpty || _pendingInput.length >= _motionWindow) return;
    final snapshot = _queuedGamepad.removeFirst();
    int stick(double v) => (v.clamp(-1, 1) * 32767).round();
    int trigger(double v) => (v.clamp(0, 1) * 255).round();
    _input({
      'type': 'gamepad',
      'gamepad': [
        snapshot.buttons,
        snapshot.hat,
        stick(snapshot.leftX),
        stick(snapshot.leftY),
        stick(snapshot.rightX),
        stick(snapshot.rightY),
        trigger(snapshot.leftTrigger),
        trigger(snapshot.rightTrigger),
      ],
    });
  }

  Future<bool> _confirmed(Map<String, Object> message) {
    if (status != LanStatus.ready) return Future.value(false);
    final result = Completer<bool>();
    _input(message, result);
    return result.future;
  }

  void _input(Map<String, Object> message, [Completer<bool>? result]) {
    if (_pendingInput.length >= _inputLimit) {
      result?.complete(false);
      _recover(_generation);
      return;
    }
    _pendingInput.addLast((sent: _clock.elapsed, result: result));
    _send(message);
  }

  void _send(Map<String, Object> message) =>
      _socket!.sink.add(jsonEncode(message));

  void disconnect() {
    _resetConnection();
    _update(LanStatus.disconnected);
  }

  void _resetConnection() {
    ++_generation;
    _retry?.cancel();
    _retry = null;
    _closeSocket();
  }

  void _clearMotion() {
    _motionTimer?.cancel();
    _motionTimer = null;
    _motionSince = null;
    _dx = _dy = _wheel = 0;
  }

  void _closeSocket() {
    _heartbeat?.cancel();
    _heartbeat = null;
    _lastMotionSent = null;
    _queuedGamepad.clear();
    _clearMotion();
    final subscription = _subscription;
    _subscription = null;
    if (subscription != null) unawaited(subscription.cancel());
    final socket = _socket;
    _socket = null;
    if (socket != null) {
      unawaited(socket.sink.close().then<void>((_) {}, onError: (Object _) {}));
    }
    while (_pendingInput.isNotEmpty) {
      _pendingInput.removeFirst().result?.complete(false);
    }
  }

  void _update(LanStatus next, [String? message]) {
    status = next;
    error = message;
    if (next != LanStatus.awaitingApproval) _pairingPhrase = null;
    notifyListeners();
  }

  @override
  void dispose() {
    _resetConnection();
    _http.close();
    super.dispose();
  }
}
