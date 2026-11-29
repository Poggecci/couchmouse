import 'package:flutter/material.dart';
import '../app_theme.dart';
import 'package:flutter/cupertino.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../settings_providers.dart';

class StatusDot extends ConsumerWidget {
  final bool isRegistered;
  final bool? connected;

  const StatusDot({super.key, required this.isRegistered, this.connected});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isConnected =
        connected ?? ref.watch(connectionStateProvider).isConnected;
    Color dotColor = const Color(0xFF8E8E93);
    if (isConnected) {
      dotColor = const Color(0xFF34C759);
    } else if (isRegistered) {
      dotColor = const Color(0xFFFF9500);
    }

    return Container(
      width: 10,
      height: 10,
      decoration: BoxDecoration(
        color: dotColor,
        shape: BoxShape.circle,
        boxShadow: [
          BoxShadow(
            color: dotColor.withValues(alpha: 0.2),
            blurRadius: 4,
            spreadRadius: 1,
          ),
        ],
      ),
    );
  }
}

class ConnectionDashboard extends ConsumerWidget {
  final bool compact;
  final bool isRegistered;
  final VoidCallback onTap;
  final bool? connected;
  final String? title;
  final String? description;
  final IconData icon;
  final String tooltip;

  const ConnectionDashboard({
    super.key,
    this.compact = false,
    required this.isRegistered,
    required this.onTap,
    this.connected,
    this.title,
    this.description,
    this.icon = CupertinoIcons.bluetooth,
    this.tooltip = 'Bluetooth Connections',
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final connection = ref.watch(connectionStateProvider);
    final isConnected = connected ?? connection.isConnected;
    final connectedDeviceName = connection.connectedDeviceName;

    return GestureDetector(
      onTap: onTap,
      child: Padding(
        padding: compact
            ? const EdgeInsets.fromLTRB(2, 2, 2, 8)
            : const EdgeInsets.fromLTRB(16, 12, 16, 12),
        child: Container(
          padding: compact
              ? const EdgeInsets.symmetric(horizontal: 10, vertical: 1)
              : const EdgeInsets.all(16),
          decoration: BoxDecoration(
            color: context.palette.surface,
            borderRadius: BorderRadius.circular(12),
            border: Border.all(
              color: context.palette.ink.withValues(alpha: 0.08),
              width: 1.0,
            ),
          ),
          child: Row(
            children: [
              if (compact) const SizedBox(width: 4),
              StatusDot(isRegistered: isRegistered, connected: isConnected),
              if (compact) ...[
                const SizedBox(width: 8),
                Text(
                  title ?? (isConnected ? "Connected" : "Disconnected"),
                  style: TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w600,
                    color: context.palette.ink.withValues(alpha: 0.87),
                    letterSpacing: 0.5,
                  ),
                ),
                const Spacer(),
              ] else ...[
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        title ?? (isConnected ? "Connected" : "Not Connected"),
                        style: TextStyle(
                          fontSize: 16,
                          fontWeight: FontWeight.w700,
                          color: context.palette.ink,
                        ),
                      ),
                      const SizedBox(height: 2),
                      Text(
                        description ??
                            (isConnected
                                ? "Connected to ${connectedDeviceName ?? 'Host Laptop'}"
                                : "Tap to connect or pair a device"),
                        maxLines: description == null ? 1 : 3,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: 12,
                          color: context.palette.ink.withValues(
                            alpha: description == null ? 0.4 : 0.65,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ],
              IconButton(
                onPressed: onTap,
                icon: Icon(icon),
                color: context.palette.ink.withValues(alpha: 0.8),
                padding: EdgeInsets.zero,
                constraints: const BoxConstraints(),
                iconSize: compact ? 18 : 22,
                tooltip: tooltip,
              ),
            ],
          ),
        ),
      ),
    );
  }
}
