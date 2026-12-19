import 'dart:async';

import 'package:fl_clash/common/common.dart';
import 'package:fl_clash/core/core.dart';
import 'package:fl_clash/models/models.dart';
import 'package:fl_clash/providers/config.dart';
import 'package:fl_clash/providers/core.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';

part 'generated/netbird.g.dart';

const netBirdSetupKeyStorageKey = 'netbird.setup-key';

class NetBirdState {
  const NetBirdState({
    this.status,
    this.hasSetupKey = false,
    this.error,
    this.syncing = false,
  });

  final NetBirdRuntimeStatus? status;
  final bool hasSetupKey;
  final String? error;
  final bool syncing;

  NetBirdState copyWith({
    NetBirdRuntimeStatus? status,
    bool? hasSetupKey,
    String? error,
    bool clearError = false,
    bool? syncing,
  }) {
    return NetBirdState(
      status: status ?? this.status,
      hasSetupKey: hasSetupKey ?? this.hasSetupKey,
      error: clearError ? null : error ?? this.error,
      syncing: syncing ?? this.syncing,
    );
  }
}

@Riverpod(keepAlive: true)
FlutterSecureStorage netBirdSecureStorage(Ref ref) {
  return const FlutterSecureStorage();
}

@Riverpod(keepAlive: true)
class NetBirdController extends _$NetBirdController {
  Future<void> _syncQueue = Future.value();

  @override
  NetBirdState build() {
    return const NetBirdState();
  }

  String _errorMessage(Object error) {
    if (error is CoreMethodException) {
      if (error.code == 'netbird_setup_key_required') {
        return currentAppLocalizations.netBirdSetupKeyRequired;
      }
      return error.message;
    }
    return compactError(error);
  }

  Future<String> _readSetupKey() async {
    final storage = ref.read(netBirdSecureStorageProvider);
    return (await storage.read(key: netBirdSetupKeyStorageKey))?.trim() ?? '';
  }

  Future<void> initialize() async {
    try {
      final key = await _readSetupKey();
      if (!ref.mounted) return;
      state = state.copyWith(hasSetupKey: key.isNotEmpty);
      await syncToCore();
    } catch (error) {
      if (!ref.mounted) return;
      state = state.copyWith(error: _errorMessage(error), syncing: false);
    }
  }

  Future<void> setSetupKey(String value) async {
    final key = value.trim();
    if (key.isEmpty) {
      return;
    }
    final storage = ref.read(netBirdSecureStorageProvider);
    await storage.write(key: netBirdSetupKeyStorageKey, value: key);
    if (!ref.mounted) return;
    state = state.copyWith(hasSetupKey: true, clearError: true);
    await syncToCore();
  }

  Future<void> syncToCore() {
    _syncQueue = _syncQueue.then(
      (_) => _syncToCoreNow(),
      onError: (_) => _syncToCoreNow(),
    );
    return _syncQueue;
  }

  Future<bool> clearCredentials() async {
    var cleared = false;
    _syncQueue = _syncQueue.then(
      (_) async => cleared = await _clearCredentialsNow(),
      onError: (_) async => cleared = await _clearCredentialsNow(),
    );
    await _syncQueue;
    return cleared;
  }

  Future<bool> _clearCredentialsNow() async {
    if (!ref.mounted) return false;
    state = state.copyWith(syncing: true, clearError: true);
    try {
      await ref.read(coreHandlerProvider).clearNetBird();
    } catch (error) {
      if (!ref.mounted) return false;
      state = state.copyWith(error: _errorMessage(error), syncing: false);
      return false;
    }
    Object? storageError;
    try {
      await ref
          .read(netBirdSecureStorageProvider)
          .delete(key: netBirdSetupKeyStorageKey);
    } catch (error) {
      storageError = error;
    }
    if (!ref.mounted) return false;
    ref
        .read(netBirdSettingProvider.notifier)
        .update((state) => state.copyWith(enable: false));
    if (storageError != null) {
      state = state.copyWith(
        error: _errorMessage(storageError),
        syncing: false,
      );
      await refreshStatus();
      return false;
    }
    state = state.copyWith(
      hasSetupKey: false,
      syncing: false,
      clearError: true,
    );
    await refreshStatus();
    return true;
  }

  Future<void> _syncToCoreNow() async {
    if (!ref.mounted) return;
    state = state.copyWith(syncing: true, clearError: true);
    final core = ref.read(coreHandlerProvider);
    String key;
    try {
      key = await _readSetupKey();
    } catch (error) {
      if (ref.mounted) {
        state = state.copyWith(error: _errorMessage(error), syncing: false);
      }
      return;
    }
    if (!ref.mounted) return;
    final props = ref.read(netBirdSettingProvider);
    state = state.copyWith(hasSetupKey: key.isNotEmpty);
    try {
      if (props.enable && key.isEmpty) {
        await core.setupNetBird(
          enabled: false,
          managementUrl: props.managementUrl.trim(),
          deviceName: props.deviceName.trim(),
          setupKey: '',
          inbound: props.inbound,
        );
        if (!ref.mounted) return;
        state = state.copyWith(
          error: currentAppLocalizations.netBirdSetupKeyRequired,
          syncing: false,
        );
        await refreshStatus();
        return;
      }
      await core.setupNetBird(
        enabled: props.enable,
        managementUrl: props.managementUrl.trim(),
        deviceName: props.deviceName.trim(),
        setupKey: key,
        inbound: props.inbound,
      );
      if (!ref.mounted) return;
      state = state.copyWith(syncing: false, clearError: true);
      await refreshStatus();
    } catch (error) {
      if (!ref.mounted) return;
      state = state.copyWith(error: _errorMessage(error), syncing: false);
    }
  }

  Future<void> refreshStatus() async {
    try {
      final status = await ref.read(coreHandlerProvider).getNetBirdStatus();
      if (!ref.mounted) return;
      state = state.copyWith(status: status);
    } catch (_) {
      // The core may be reconnecting; the page refreshes on demand.
    }
  }

  void applyStatus(NetBirdRuntimeStatus status) {
    if (!ref.mounted) return;
    state = state.copyWith(status: status);
  }
}
