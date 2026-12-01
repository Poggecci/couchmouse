import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';

import '../app_theme.dart';
import '../mouse_input.dart';

class ClickButtons extends StatelessWidget {
  const ClickButtons({
    super.key,
    required this.compact,
    required this.immediate,
    required this.leftActive,
    required this.rightActive,
    required this.onButtonChanged,
  });

  final bool compact;
  final bool immediate;
  final bool leftActive;
  final bool rightActive;
  final void Function(int button, bool pressed) onButtonChanged;

  Widget _buildButton(BuildContext context, int button) {
    final left = button == MouseInput.left;
    final active = left ? leftActive : rightActive;
    final label = left ? 'LEFT' : 'RIGHT';
    final ink = context.palette.ink;
    const radius = Radius.circular(15);
    void change(bool pressed) => onButtonChanged(button, pressed);

    final face = AnimatedContainer(
      duration: const Duration(milliseconds: 60),
      decoration: BoxDecoration(
        color: active ? ink.withValues(alpha: 0.04) : Colors.transparent,
        borderRadius: left
            ? const BorderRadius.horizontal(left: radius)
            : const BorderRadius.horizontal(right: radius),
      ),
      child: Center(
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            if (!compact) ...[
              Icon(
                Icons.mouse_outlined,
                color: ink.withValues(alpha: active ? 0.8 : 0.15),
                size: 22,
              ),
              const SizedBox(height: 6),
            ],
            Text(
              compact ? label : '$label CLICK',
              style: TextStyle(
                color: active ? ink : ink.withValues(alpha: 0.4),
                fontWeight: FontWeight.w600,
                fontSize: compact ? 11 : 13,
                letterSpacing: 0.8,
              ),
            ),
          ],
        ),
      ),
    );

    if (immediate) {
      return _ImmediateButton(onChanged: change, child: face);
    }
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTapDown: (_) => change(true),
      onTapUp: (_) => change(false),
      onTapCancel: () => change(false),
      child: face,
    );
  }

  @override
  Widget build(BuildContext context) {
    final dividerColor = context.palette.ink.withValues(alpha: 0.08);
    return Container(
      height: compact ? 50 : 95,
      decoration: BoxDecoration(
        color: context.palette.surface,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: dividerColor),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Expanded(child: _buildButton(context, MouseInput.left)),
          Container(width: 0.5, color: dividerColor),
          Expanded(child: _buildButton(context, MouseInput.right)),
        ],
      ),
    );
  }
}

/// Starts a hold on contact so a second finger can move the trackpad.
class _ImmediateButton extends StatefulWidget {
  const _ImmediateButton({required this.onChanged, required this.child});

  final ValueChanged<bool> onChanged;
  final Widget child;

  @override
  State<_ImmediateButton> createState() => _ImmediateButtonState();
}

class _ImmediateButtonState extends State<_ImmediateButton> {
  final _pointers = <int>{};

  void _releasePointer(PointerEvent event) {
    if (_pointers.remove(event.pointer) && _pointers.isEmpty) {
      widget.onChanged(false);
    }
  }

  @override
  Widget build(BuildContext context) => Semantics(
    button: true,
    onTap: () {
      if (_pointers.isNotEmpty) return;
      widget.onChanged(true);
      widget.onChanged(false);
    },
    child: Listener(
      behavior: HitTestBehavior.opaque,
      onPointerDown: (event) {
        if (event.buttons & kPrimaryButton == 0) return;
        if (_pointers.add(event.pointer) && _pointers.length == 1) {
          widget.onChanged(true);
        }
      },
      onPointerUp: _releasePointer,
      onPointerCancel: _releasePointer,
      child: widget.child,
    ),
  );
}
