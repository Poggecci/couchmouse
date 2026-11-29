import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'lan_mouse_output.dart';
import 'mouse_input.dart';
import 'settings_providers.dart';
import 'widgets/click_buttons.dart';
import 'widgets/scroll_wheel.dart';
import 'widgets/trackpad.dart';

class LanMouseScreen extends ConsumerStatefulWidget {
  const LanMouseScreen({super.key});

  @override
  ConsumerState<LanMouseScreen> createState() => _LanMouseScreenState();
}

class _LanMouseScreenState extends ConsumerState<LanMouseScreen>
    with WidgetsBindingObserver {
  late final _output = LanMouseOutput(Uri.base);
  late final _mouse = MouseInput(_output);
  final _code = TextEditingController();
  bool _reconnectOnResume = false;
  bool _wasReady = false;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _output.addListener(_connectionChanged);
    unawaited(_output.connect());
  }

  void _connectionChanged() {
    final ready = _output.status == LanStatus.ready;
    if (_wasReady && !ready) _mouse.release();
    if (ready) _code.clear();
    _wasReady = ready;
    setState(() {});
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed && _reconnectOnResume) {
      _reconnectOnResume = false;
      unawaited(_output.connect());
    } else if (state == AppLifecycleState.hidden ||
        state == AppLifecycleState.paused ||
        state == AppLifecycleState.detached) {
      if (_output.status == LanStatus.ready ||
          _output.status == LanStatus.connecting) {
        _reconnectOnResume = true;
        _disconnect();
      }
    }
  }

  void _disconnect() {
    _mouse.release();
    _output.disconnect();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _output.removeListener(_connectionChanged);
    _mouse.release();
    _output.dispose();
    _code.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final ready = _output.status == LanStatus.ready;
    return Scaffold(
      appBar: AppBar(
        title: const Text('CouchMouse'),
        actions: [
          if (ready)
            IconButton(
              tooltip: 'Mouse settings',
              onPressed: () => showModalBottomSheet<void>(
                context: context,
                isScrollControlled: true,
                showDragHandle: true,
                builder: (_) => const _MouseSettings(),
              ),
              icon: const Icon(Icons.tune),
            ),
          if (ready)
            IconButton(
              tooltip: 'Disconnect',
              onPressed: _disconnect,
              icon: const Icon(Icons.link_off),
            ),
        ],
      ),
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
          child: ready ? _buildMouse() : _buildConnection(),
        ),
      ),
    );
  }

  Widget _buildConnection() {
    final status = _output.status;
    return Center(
      child: SingleChildScrollView(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 380),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(switch (status) {
                LanStatus.connecting => 'Connecting to Cheese Board…',
                LanStatus.pairing => 'Pair with Cheese Board',
                LanStatus.awaitingApproval => 'Approve on your computer',
                _ => 'Connect to Cheese Board',
              }, style: Theme.of(context).textTheme.headlineSmall),
              const SizedBox(height: 8),
              Text(Uri.base.authority),
              if (status == LanStatus.pairing) ...[
                const SizedBox(height: 20),
                TextField(
                  controller: _code,
                  decoration: const InputDecoration(
                    labelText: 'Pairing code',
                    border: OutlineInputBorder(),
                  ),
                  keyboardType: TextInputType.number,
                  textInputAction: TextInputAction.go,
                  maxLength: 8,
                  inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                  onChanged: (_) => setState(() {}),
                  onSubmitted: (code) {
                    if (code.length == 8) unawaited(_output.pair(code));
                  },
                ),
                FilledButton(
                  onPressed: _code.text.length == 8
                      ? () => unawaited(_output.pair(_code.text))
                      : null,
                  child: const Text('Pair'),
                ),
              ],
              if (status == LanStatus.disconnected) ...[
                const SizedBox(height: 16),
                FilledButton(
                  onPressed: _output.connect,
                  child: const Text('Connect'),
                ),
              ],
              if (status == LanStatus.connecting ||
                  status == LanStatus.awaitingApproval) ...[
                const SizedBox(height: 20),
                const LinearProgressIndicator(),
              ],
              if (_output.error case final error?) ...[
                const SizedBox(height: 12),
                Text(
                  error,
                  style: TextStyle(color: Theme.of(context).colorScheme.error),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildMouse() {
    final settings = ref.watch(settingsProvider);
    return Column(
      children: [
        Expanded(
          child: LayoutBuilder(
            builder: (context, constraints) => Row(
              children: [
                Expanded(
                  child: Trackpad(
                    height: constraints.maxHeight,
                    sensitivity: settings.sensitivity,
                    mouseAcceleration: settings.mouseAcceleration,
                    invertTwoFingerScroll: settings.invertTwoFingerScroll,
                    scrollSensitivity: settings.effectiveScrollSensitivity,
                    trackball: settings.trackball,
                    trackballFriction: settings.trackballFriction,
                    onReport: _mouse.move,
                    onTap: _mouse.tap,
                  ),
                ),
                const SizedBox(width: 12),
                ScrollWheel(
                  height: constraints.maxHeight,
                  invertScroll: settings.invertTwoFingerScroll,
                  scrollSensitivity: settings.effectiveScrollSensitivity,
                  scrollMomentum: settings.scrollMomentum,
                  onScroll: (wheel) => _mouse.move(dx: 0, dy: 0, wheel: wheel),
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 12),
        ClickButtons.forMouse(
          mouse: _mouse,
          onChanged: () => setState(() {}),
          compact: MediaQuery.orientationOf(context) == Orientation.landscape,
          immediate: true,
        ),
      ],
    );
  }
}

class _MouseSettings extends ConsumerWidget {
  const _MouseSettings();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final mouse = ref.watch(settingsProvider);
    final settings = ref.read(settingsProvider.notifier);
    Widget slider(
      String label,
      double value,
      double min,
      double max,
      ValueChanged<double> change, {
      int? divisions,
    }) => ListTile(
      title: Text(label),
      subtitle: Slider(
        value: value,
        min: min,
        max: max,
        divisions: divisions,
        label: value.toStringAsFixed(max > 100 ? 0 : 2),
        onChanged: change,
      ),
    );

    return SafeArea(
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxHeight: MediaQuery.sizeOf(context).height * .75,
        ),
        child: ListView(
          shrinkWrap: true,
          children: [
            slider(
              'Pointer sensitivity',
              mouse.sensitivity,
              200,
              8000,
              (value) => settings.updateSensitivity(value),
            ),
            SwitchListTile(
              title: const Text('Pointer acceleration'),
              value: mouse.mouseAcceleration,
              onChanged: settings.updateMouseAcceleration,
            ),
            slider(
              'Scroll speed',
              mouse.scrollSensitivity,
              1,
              5,
              (value) => settings.updateScrollSensitivity(value),
              divisions: 16,
            ),
            SwitchListTile(
              title: const Text('Reverse scroll direction'),
              value: mouse.invertTwoFingerScroll,
              onChanged: settings.updateInvertTwoFingerScroll,
            ),
            slider(
              'Scroll momentum',
              mouse.scrollMomentum,
              0,
              1,
              (value) => settings.updateScrollMomentum(value),
            ),
            SwitchListTile(
              title: const Text('Trackball glide'),
              value: mouse.trackball,
              onChanged: settings.updateTrackball,
            ),
            if (mouse.trackball)
              slider(
                'Trackball friction',
                mouse.trackballFriction,
                0,
                1,
                (value) => settings.updateTrackballFriction(value),
              ),
          ],
        ),
      ),
    );
  }
}
