import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../lan_input.dart';
import 'web_connection_panel.dart';

class LanConnectionSheet extends StatefulWidget {
  const LanConnectionSheet({super.key, required this.connection});

  final LanInput connection;

  @override
  State<LanConnectionSheet> createState() => _LanConnectionSheetState();
}

class _LanConnectionSheetState extends State<LanConnectionSheet> {
  final _code = TextEditingController();
  bool _submitted = false;

  @override
  void initState() {
    super.initState();
    widget.connection.addListener(_closeAfterConnect);
  }

  void _closeAfterConnect() {
    if (_submitted &&
        widget.connection.status == LanStatus.ready &&
        ModalRoute.of(context)?.isCurrent == true) {
      Navigator.pop(context);
    }
  }

  void _pair(String code) {
    if (code.length != 8) return;
    FocusScope.of(context).unfocus();
    _submitted = true;
    unawaited(widget.connection.pair(code));
  }

  @override
  void dispose() {
    widget.connection.removeListener(_closeAfterConnect);
    _code.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final connection = widget.connection;
    return AnimatedPadding(
      duration: const Duration(milliseconds: 120),
      padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
      child: SafeArea(
        child: ListenableBuilder(
          listenable: connection,
          builder: (context, _) {
            final status = connection.status;
            return WebConnectionPanel(
              title: 'Cheese Board',
              description:
                  connection.error ??
                  switch (status) {
                    LanStatus.pairing =>
                      'Scan the QR code in Cheese Board, or enter the code shown on your computer.',
                    LanStatus.awaitingApproval =>
                      'Compare this phrase with Cheese Board on your computer. Select Approve there only if both phrases match.',
                    LanStatus.ready =>
                      'Connected to ${connection.origin.authority}',
                    LanStatus.disconnected =>
                      'Connect to ${connection.origin.authority}',
                    LanStatus.connecting => 'Connecting to your computer…',
                    LanStatus.reconnecting =>
                      'The connection was interrupted. CouchMouse is reconnecting…',
                  },
              children: [
                if (connection.pairingPhrase case final phrase?) ...[
                  const SizedBox(height: 16),
                  Text(
                    phrase,
                    style: Theme.of(context).textTheme.headlineSmall,
                  ),
                ],
                if (status == LanStatus.pairing) ...[
                  const SizedBox(height: 20),
                  TextField(
                    controller: _code,
                    decoration: const InputDecoration(
                      labelText: 'Pairing code',
                      border: OutlineInputBorder(),
                      counterText: '',
                    ),
                    keyboardType: TextInputType.number,
                    textInputAction: TextInputAction.go,
                    maxLength: 8,
                    autocorrect: false,
                    enableSuggestions: false,
                    inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                    onChanged: (_) => setState(() {}),
                    onSubmitted: _pair,
                  ),
                  const SizedBox(height: 12),
                  FilledButton(
                    onPressed: _code.text.length == 8
                        ? () => _pair(_code.text)
                        : null,
                    child: const Text('Pair'),
                  ),
                ],
                if (status == LanStatus.disconnected ||
                    status == LanStatus.ready ||
                    status == LanStatus.reconnecting) ...[
                  const SizedBox(height: 16),
                  FilledButton(
                    onPressed: status == LanStatus.disconnected
                        ? () {
                            _submitted = true;
                            connection.connect();
                          }
                        : () {
                            connection.disconnect();
                            Navigator.pop(context);
                          },
                    child: Text(switch (status) {
                      LanStatus.disconnected => 'Retry',
                      LanStatus.reconnecting => 'Stop reconnecting',
                      _ => 'Disconnect',
                    }),
                  ),
                ],
              ],
            );
          },
        ),
      ),
    );
  }
}
