import 'package:fl_clash/core/controller.dart';
import 'package:fl_clash/core/desktop/model.dart';
import 'package:fl_clash/core/interface.dart';
import 'package:fl_clash/core/method.dart';
import 'package:fl_clash/core/spill.dart';
import 'package:fl_clash/models/models.dart';
import 'package:fl_clash/providers/config.dart';
import 'package:fl_clash/providers/core.dart';
import 'package:fl_clash/providers/netbird.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:riverpod/riverpod.dart';

class _SetupCall {
  const _SetupCall({
    required this.enabled,
    required this.managementUrl,
    required this.deviceName,
    required this.setupKey,
    required this.inbound,
  });

  final bool enabled;
  final String managementUrl;
  final String deviceName;
  final String setupKey;
  final bool inbound;
}

class _FakeCore extends CoreHandlerInterface {
  final setups = <_SetupCall>[];
  Map<String, Object?>? status;
  Exception? setupError;
  Exception? clearError;
  int clears = 0;

  @override
  Future<CoreLifecycleResult> start() async => _result;

  @override
  Future<CoreLifecycleResult> restart() => start();

  @override
  Future<CoreLifecycleResult> stop() => start();

  @override
  Future<CoreLifecycleResult> close() => start();

  @override
  Future<Object?> invokeMethod({
    required CoreMethod method,
    Object? arguments,
    Duration? timeout,
    CoreResultModel? model,
  }) async {
    if (method == CoreMethod.netbirdSetup) {
      final error = setupError;
      if (error != null) {
        throw error;
      }
      final args = Map<String, Object?>.from(arguments! as Map);
      setups.add(
        _SetupCall(
          enabled: args['enabled']! as bool,
          managementUrl: args['management-url']! as String,
          deviceName: args['device-name']! as String,
          setupKey: args['setup-key']! as String,
          inbound: args['inbound']! as bool,
        ),
      );
      return null;
    }
    if (method == CoreMethod.netbirdStatus) {
      return status;
    }
    if (method == CoreMethod.netbirdClear) {
      clears++;
      final error = clearError;
      if (error != null) {
        throw error;
      }
      status = {
        ...?status,
        'enabled': false,
        'running': false,
        'connected': false,
        'has-identity': false,
      };
      return null;
    }
    return null;
  }
}

const _result = CoreLifecycleResult(
  revision: 1,
  outcome: CoreLifecycleOutcome.applied,
);

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  late _FakeCore core;
  late ProviderContainer container;

  setUp(() {
    FlutterSecureStorage.setMockInitialValues({});
    core = _FakeCore();
    container = ProviderContainer(
      overrides: [
        coreHandlerProvider.overrideWithValue(CoreController.scoped(core)),
      ],
    );
    container.listen(netBirdSettingProvider, (_, _) {});
  });

  tearDown(() => container.dispose());

  test('initialize with no key keeps NetBird disabled in the core', () async {
    await container.read(netBirdControllerProvider.notifier).initialize();

    expect(core.setups, hasLength(1));
    expect(core.setups.single.enabled, isFalse);
    expect(core.setups.single.setupKey, isEmpty);
    expect(core.setups.single.inbound, isTrue);
    final state = container.read(netBirdControllerProvider);
    expect(state.hasSetupKey, isFalse);
    expect(state.error, isNull);
  });

  test('enabling without a setup key errors and stays disconnected', () async {
    container
        .read(netBirdSettingProvider.notifier)
        .update((state) => state.copyWith(enable: true));

    await container.read(netBirdControllerProvider.notifier).syncToCore();

    final state = container.read(netBirdControllerProvider);
    expect(state.hasSetupKey, isFalse);
    expect(state.error, isNotNull);
    expect(core.setups.last.enabled, isFalse);
    expect(core.setups.last.setupKey, isEmpty);
  });

  test('a saved key is stored securely and sent to the core', () async {
    container
        .read(netBirdSettingProvider.notifier)
        .update(
          (state) => state.copyWith(
            enable: true,
            managementUrl: 'https://api.netbird.io',
            deviceName: 'Pixel',
          ),
        );

    await container
        .read(netBirdControllerProvider.notifier)
        .setSetupKey('  test-setup-key  ');

    final storage = container.read(netBirdSecureStorageProvider);
    expect(
      await storage.read(key: netBirdSetupKeyStorageKey),
      'test-setup-key',
    );
    expect(core.setups.last.enabled, isTrue);
    expect(core.setups.last.managementUrl, 'https://api.netbird.io');
    expect(core.setups.last.deviceName, 'Pixel');
    expect(core.setups.last.setupKey, 'test-setup-key');
    expect(core.setups.last.inbound, isTrue);
    expect(container.read(netBirdControllerProvider).hasSetupKey, isTrue);
  });

  test('the inbound setting is sent to the core', () async {
    container
        .read(netBirdSettingProvider.notifier)
        .update((state) => state.copyWith(enable: true, inbound: false));
    FlutterSecureStorage.setMockInitialValues({
      netBirdSetupKeyStorageKey: 'saved-key',
    });
    await container.read(netBirdControllerProvider.notifier).initialize();

    expect(core.setups.last.enabled, isTrue);
    expect(core.setups.last.inbound, isFalse);
  });

  test('clearing credentials removes the key and disables NetBird', () async {
    FlutterSecureStorage.setMockInitialValues({
      netBirdSetupKeyStorageKey: 'saved-key',
    });
    container
        .read(netBirdSettingProvider.notifier)
        .update(
          (state) => state.copyWith(
            enable: true,
            managementUrl: 'https://api.netbird.io',
            deviceName: 'Pixel',
          ),
        );
    await container.read(netBirdControllerProvider.notifier).initialize();

    final cleared = await container
        .read(netBirdControllerProvider.notifier)
        .clearCredentials();

    expect(cleared, isTrue);
    expect(core.clears, 1);
    final storage = container.read(netBirdSecureStorageProvider);
    expect(await storage.read(key: netBirdSetupKeyStorageKey), isNull);
    expect(container.read(netBirdSettingProvider).enable, isFalse);
    expect(
      container.read(netBirdSettingProvider).managementUrl,
      'https://api.netbird.io',
    );
    final state = container.read(netBirdControllerProvider);
    expect(state.hasSetupKey, isFalse);
    expect(state.error, isNull);
  });

  test('clearing credentials keeps the key when the core fails', () async {
    FlutterSecureStorage.setMockInitialValues({
      netBirdSetupKeyStorageKey: 'saved-key',
    });
    container
        .read(netBirdSettingProvider.notifier)
        .update((state) => state.copyWith(enable: true));
    await container.read(netBirdControllerProvider.notifier).initialize();
    core.clearError = Exception('clear failed');

    final cleared = await container
        .read(netBirdControllerProvider.notifier)
        .clearCredentials();

    expect(cleared, isFalse);
    expect(core.clears, 1);
    final storage = container.read(netBirdSecureStorageProvider);
    expect(await storage.read(key: netBirdSetupKeyStorageKey), 'saved-key');
    expect(container.read(netBirdSettingProvider).enable, isTrue);
    expect(container.read(netBirdControllerProvider).error, isNotNull);
  });

  test('a core validation error is surfaced without a fake fallback', () async {
    core.setupError = const CoreMethodException(
      code: 'netbird_setup_key_required',
      message: 'setup key required',
    );
    container
        .read(netBirdSettingProvider.notifier)
        .update((state) => state.copyWith(enable: true));

    await container.read(netBirdControllerProvider.notifier).syncToCore();

    expect(container.read(netBirdControllerProvider).error, isNotNull);
    expect(core.setups, isEmpty);
  });

  test('refreshStatus reads the runtime status', () async {
    core.status = {
      'enabled': true,
      'configured': true,
      'running': true,
      'connected': true,
      'netbird-ip': '100.64.0.2',
    };

    await container.read(netBirdControllerProvider.notifier).refreshStatus();

    expect(
      container.read(netBirdControllerProvider).status?.netBirdIp,
      '100.64.0.2',
    );
  });

  test('runtime updates are applied to the controller state', () {
    final status = NetBirdRuntimeStatus.fromJson({
      'enabled': true,
      'configured': true,
      'running': true,
      'connected': true,
      'netbird-ip': '100.64.0.2',
    });
    container.read(netBirdControllerProvider.notifier).applyStatus(status);

    expect(
      container.read(netBirdControllerProvider).status?.netBirdIp,
      '100.64.0.2',
    );
  });
}
