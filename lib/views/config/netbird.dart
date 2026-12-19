import 'dart:async';

import 'package:fl_clash/common/common.dart';
import 'package:fl_clash/features/form/form.dart';
import 'package:fl_clash/l10n/l10n.dart';
import 'package:fl_clash/providers/config.dart';
import 'package:fl_clash/providers/netbird.dart';
import 'package:fl_clash/ui/icons/icons.dart';
import 'package:fl_clash/widgets/widgets.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

class NetBirdView extends ConsumerStatefulWidget {
  const NetBirdView({super.key});

  @override
  ConsumerState<NetBirdView> createState() => _NetBirdViewState();
}

class _NetBirdViewState extends ConsumerState<NetBirdView> {
  @override
  void initState() {
    super.initState();
    unawaited(ref.read(netBirdControllerProvider.notifier).refreshStatus());
  }

  Future<void> _editSetupKey() async {
    final appLocalizations = context.appLocalizations;
    final value = await dialogs.showCommonDialog<String>(
      child: InputDialog(
        title: appLocalizations.netBirdSetupKey,
        value: '',
        labelText: appLocalizations.netBirdSetupKey,
        obscureText: true,
        maxLength: TextInputLimits.password,
        inputFormatters: TextInputLimits.limit(TextInputLimits.password),
        validator: (text) => text == null || text.trim().isEmpty
            ? appLocalizations.emptyTip(appLocalizations.netBirdSetupKey)
            : null,
      ),
    );
    if (value == null || !mounted) {
      return;
    }
    await ref.read(netBirdControllerProvider.notifier).setSetupKey(value);
  }

  Future<void> _clearCredentials() async {
    final appLocalizations = context.appLocalizations;
    final confirmed = await dialogs.showMessage(
      title: appLocalizations.netBirdClearCredentials,
      message: TextSpan(text: appLocalizations.netBirdClearCredentialsConfirm),
      destructive: true,
      confirmText: appLocalizations.delete,
    );
    if (confirmed != true || !mounted) {
      return;
    }
    final cleared = await ref
        .read(netBirdControllerProvider.notifier)
        .clearCredentials();
    if (cleared && mounted) {
      dialogs.showBanner(
        appLocalizations.netBirdCredentialsCleared,
        level: BannerLevel.success,
      );
    }
  }

  String _statusLabel(AppLocalizations l, NetBirdState state) {
    final status = state.status;
    if (status == null) {
      return l.netBirdNotRunning;
    }
    if (!status.enabled) {
      return l.netBirdDisabled;
    }
    if (status.starting) {
      return l.netBirdConnecting;
    }
    if (status.running && status.connected) {
      return l.connected;
    }
    if (status.running) {
      return l.netBirdConnecting;
    }
    return l.netBirdNotRunning;
  }

  List<String> _statusDetails(AppLocalizations l, NetBirdState state) {
    final lines = <String>[];
    final status = state.status;
    if (status == null) {
      return lines;
    }
    final addresses = [
      if (status.netBirdIp.isNotEmpty) status.netBirdIp,
      if (status.netBirdIpv6.isNotEmpty) status.netBirdIpv6,
    ];
    if (addresses.isNotEmpty) {
      lines.add('${l.address}: ${addresses.join(', ')}');
    }
    if (status.fqdn.isNotEmpty) {
      lines.add('FQDN: ${status.fqdn}');
    }
    if (status.peers.isNotEmpty) {
      lines.add('${l.peers}: ${status.connectedPeers}/${status.peers.length}');
    }
    return lines;
  }

  @override
  Widget build(BuildContext context) {
    final appLocalizations = context.appLocalizations;
    final state = ref.watch(netBirdControllerProvider);
    final details = _statusDetails(appLocalizations, state);
    final error = (state.error ?? state.status?.error ?? '').trim();
    final hasCredentials =
        state.hasSetupKey || state.status?.hasIdentity == true;
    final colorScheme = context.colorScheme;
    return Scaffold(
      title: appLocalizations.netBird,
      body: ListView(
        padding: context.listInsets.page().copyWith(
          top: context.sectionsTopPadding,
          bottom: 16 + context.bottomInset,
        ),
        children: [
          if (error.isNotEmpty) ErrorBanner(message: error),
          generateSection(
            items: [
              ListItem(
                leading: const GlyphIcon(AppGlyphs.connections),
                title: Text(_statusLabel(appLocalizations, state)),
                subtitle: details.isEmpty ? null : Text(details.join('\n')),
              ),
            ],
          ),
          generateSection(
            items: [
              ConfigToggleItem(
                title: (l) => l.enableNetBird,
                selector: netBirdSettingProvider.select(
                  (state) => state.enable,
                ),
                onChanged: (ref, value) {
                  ref
                      .read(netBirdSettingProvider.notifier)
                      .update((state) => state.copyWith(enable: value));
                  unawaited(
                    ref.read(netBirdControllerProvider.notifier).syncToCore(),
                  );
                },
              ),
              ConfigToggleItem(
                title: (l) => l.netBirdInbound,
                subtitle: (l) => l.netBirdInboundSubtitle,
                selector: netBirdSettingProvider.select(
                  (state) => state.inbound,
                ),
                onChanged: (ref, value) {
                  ref
                      .read(netBirdSettingProvider.notifier)
                      .update((state) => state.copyWith(inbound: value));
                  unawaited(
                    ref.read(netBirdControllerProvider.notifier).syncToCore(),
                  );
                },
              ),
              ConfigTextItem(
                title: (l) => l.netBirdManagementUrl,
                maxLength: TextInputLimits.url,
                keyboardType: TextInputType.url,
                allowEmpty: true,
                normalize: (value) => value.trim(),
                validator: (value, l) {
                  final url = value?.trim() ?? '';
                  return url.isEmpty || url.isUrl
                      ? null
                      : l.urlTip(l.netBirdManagementUrl);
                },
                selector: netBirdSettingProvider.select(
                  (state) => state.managementUrl,
                ),
                onChanged: (ref, value) {
                  ref
                      .read(netBirdSettingProvider.notifier)
                      .update((state) => state.copyWith(managementUrl: value));
                  unawaited(
                    ref.read(netBirdControllerProvider.notifier).syncToCore(),
                  );
                },
              ),
              ConfigTextItem(
                title: (l) => l.netBirdDeviceName,
                maxLength: TextInputLimits.name,
                normalize: (value) => value.trim(),
                selector: netBirdSettingProvider.select(
                  (state) => state.deviceName,
                ),
                onChanged: (ref, value) {
                  ref
                      .read(netBirdSettingProvider.notifier)
                      .update((state) => state.copyWith(deviceName: value));
                  unawaited(
                    ref.read(netBirdControllerProvider.notifier).syncToCore(),
                  );
                },
              ),
              ListItem(
                title: Text(appLocalizations.netBirdSetupKey),
                subtitle: Text(
                  state.hasSetupKey
                      ? appLocalizations.netBirdSetupKeyConfigured
                      : appLocalizations.netBirdSetupKeyNotConfigured,
                ),
                onTap: _editSetupKey,
              ),
            ],
          ),
          if (hasCredentials)
            generateSection(
              items: [
                ListItem(
                  leading: GlyphIcon(
                    AppGlyphs.delete,
                    color: colorScheme.error,
                  ),
                  title: Text(
                    appLocalizations.netBirdClearCredentials,
                    style: TextStyle(color: colorScheme.error),
                  ),
                  subtitle: Text(
                    appLocalizations.netBirdClearCredentialsSubtitle,
                  ),
                  onTap: state.syncing ? null : _clearCredentials,
                ),
              ],
            ),
        ],
      ),
    );
  }
}
