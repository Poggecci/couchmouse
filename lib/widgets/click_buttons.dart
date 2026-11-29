import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import '../app_theme.dart';
import '../mouse_input.dart';

class ClickButtons extends StatelessWidget {
  final double height;
  final double fontSize;
  final bool compact;
  final bool immediate;
  final bool leftActive;
  final bool rightActive;
  final void Function(TapDownDetails) onLeftTapDown;
  final void Function(TapUpDetails) onLeftTapUp;
  final VoidCallback onLeftTapCancel;
  final void Function(TapDownDetails) onRightTapDown;
  final void Function(TapUpDetails) onRightTapUp;
  final VoidCallback onRightTapCancel;

  const ClickButtons({
    super.key,
    required this.height,
    this.fontSize = 13,
    this.compact = false,
    this.immediate = false,
    required this.leftActive,
    required this.rightActive,
    required this.onLeftTapDown,
    required this.onLeftTapUp,
    required this.onLeftTapCancel,
    required this.onRightTapDown,
    required this.onRightTapUp,
    required this.onRightTapCancel,
  });

  factory ClickButtons.forMouse({
    required MouseInput mouse,
    required VoidCallback onChanged,
    required bool compact,
    bool immediate = false,
  }) {
    void hold(int button, bool pressed) {
      mouse.hold(button, pressed);
      onChanged();
    }

    return ClickButtons(
      height: compact ? 50 : 95,
      fontSize: compact ? 11 : 13,
      compact: compact,
      immediate: immediate,
      leftActive: mouse.isHeld(MouseInput.left),
      rightActive: mouse.isHeld(MouseInput.right),
      onLeftTapDown: (_) => hold(MouseInput.left, true),
      onLeftTapUp: (_) => hold(MouseInput.left, false),
      onLeftTapCancel: () => hold(MouseInput.left, false),
      onRightTapDown: (_) => hold(MouseInput.right, true),
      onRightTapUp: (_) => hold(MouseInput.right, false),
      onRightTapCancel: () => hold(MouseInput.right, false),
    );
  }

  Widget _button({
    required GestureTapDownCallback down,
    required GestureTapUpCallback up,
    required VoidCallback cancel,
    required Widget child,
  }) {
    if (immediate) {
      return _ImmediateButton(down: down, up: up, cancel: cancel, child: child);
    }
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTapDown: down,
      onTapUp: up,
      onTapCancel: cancel,
      child: child,
    );
  }

  @override
  Widget build(BuildContext context) {
    return Container(
      height: height,
      decoration: BoxDecoration(
        color: context.palette.surface,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(
          color: context.palette.ink.withValues(alpha: 0.08),
          width: 1.0,
        ),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Expanded(
            child: _button(
              down: onLeftTapDown,
              up: onLeftTapUp,
              cancel: onLeftTapCancel,
              child: AnimatedContainer(
                duration: const Duration(milliseconds: 60),
                decoration: BoxDecoration(
                  color: leftActive
                      ? context.palette.ink.withValues(alpha: 0.04)
                      : Colors.transparent,
                  borderRadius: const BorderRadius.only(
                    topLeft: Radius.circular(15),
                    bottomLeft: Radius.circular(15),
                  ),
                ),
                child: Center(
                  child: Column(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      if (!compact) ...[
                        Icon(
                          Icons.mouse_outlined,
                          color: leftActive
                              ? context.palette.ink.withValues(alpha: 0.8)
                              : context.palette.ink.withValues(alpha: 0.15),
                          size: height < 70 ? 18 : 22,
                        ),
                        const SizedBox(height: 6),
                      ],
                      Text(
                        compact ? "LEFT" : "LEFT CLICK",
                        style: TextStyle(
                          color: leftActive
                              ? context.palette.ink
                              : context.palette.ink.withValues(alpha: 0.4),
                          fontWeight: FontWeight.w600,
                          fontSize: fontSize,
                          letterSpacing: 0.8,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
          Container(
            width: 0.5,
            color: context.palette.ink.withValues(alpha: 0.08),
          ),
          Expanded(
            child: _button(
              down: onRightTapDown,
              up: onRightTapUp,
              cancel: onRightTapCancel,
              child: AnimatedContainer(
                duration: const Duration(milliseconds: 60),
                decoration: BoxDecoration(
                  color: rightActive
                      ? context.palette.ink.withValues(alpha: 0.04)
                      : Colors.transparent,
                  borderRadius: const BorderRadius.only(
                    topRight: Radius.circular(15),
                    bottomRight: Radius.circular(15),
                  ),
                ),
                child: Center(
                  child: Column(
                    mainAxisAlignment: MainAxisAlignment.center,
                    children: [
                      if (!compact) ...[
                        Icon(
                          Icons.mouse_outlined,
                          color: rightActive
                              ? context.palette.ink.withValues(alpha: 0.8)
                              : context.palette.ink.withValues(alpha: 0.15),
                          size: height < 70 ? 18 : 22,
                        ),
                        const SizedBox(height: 6),
                      ],
                      Text(
                        compact ? "RIGHT" : "RIGHT CLICK",
                        style: TextStyle(
                          color: rightActive
                              ? context.palette.ink
                              : context.palette.ink.withValues(alpha: 0.4),
                          fontWeight: FontWeight.w600,
                          fontSize: fontSize,
                          letterSpacing: 0.8,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// The web layout reserves the button area for holds. Start the press before
/// a second contact moves the trackpad or wins a Flutter gesture arena.
class _ImmediateButton extends StatefulWidget {
  const _ImmediateButton({
    required this.down,
    required this.up,
    required this.cancel,
    required this.child,
  });

  final GestureTapDownCallback down;
  final GestureTapUpCallback up;
  final VoidCallback cancel;
  final Widget child;

  @override
  State<_ImmediateButton> createState() => _ImmediateButtonState();
}

class _ImmediateButtonState extends State<_ImmediateButton> {
  final _pointers = <int>{};

  @override
  Widget build(BuildContext context) => Semantics(
    button: true,
    onTap: () {
      if (_pointers.isNotEmpty) return;
      widget.down(TapDownDetails());
      widget.up(TapUpDetails(kind: PointerDeviceKind.touch));
    },
    child: Listener(
      behavior: HitTestBehavior.opaque,
      onPointerDown: (event) {
        if (event.buttons & kPrimaryButton == 0) return;
        if (_pointers.add(event.pointer) && _pointers.length == 1) {
          widget.down(
            TapDownDetails(
              globalPosition: event.position,
              localPosition: event.localPosition,
              kind: event.kind,
            ),
          );
        }
      },
      onPointerUp: (event) {
        if (_pointers.remove(event.pointer) && _pointers.isEmpty) {
          widget.up(
            TapUpDetails(
              globalPosition: event.position,
              localPosition: event.localPosition,
              kind: event.kind,
            ),
          );
        }
      },
      onPointerCancel: (event) {
        if (_pointers.remove(event.pointer) && _pointers.isEmpty) {
          widget.cancel();
        }
      },
      child: widget.child,
    ),
  );
}
