import 'package:fl_clash/common/app_localizations.dart';
import 'package:fl_clash/core/controller.dart';
import 'package:fl_clash/core/desktop/model.dart';
import 'package:fl_clash/core/interface.dart';
import 'package:fl_clash/core/method.dart';
import 'package:fl_clash/core/spill.dart';
import 'package:fl_clash/models/models.dart';
import 'package:fl_clash/providers/app.dart';
import 'package:fl_clash/providers/config.dart';
import 'package:fl_clash/providers/core.dart';
import 'package:fl_clash/providers/database.dart';
import 'package:fl_clash/providers/netbird.dart';
import 'package:fl_clash/state.dart';
import 'package:fl_clash/views/config/netbird.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:prism_ui/prism_ui.dart';

import '../helpers/test_app.dart';
import '../helpers/test_profiles.dart';

class _FakeCore extends CoreHandlerInterface {
  final setups = <Map<String, Object?>>[];
  int clears = 0;
  final Map<String, Object?> status = {
    'enabled': true,
    'configured': true,
    'running': true,
    'connected': true,
    'starting': false,
    'has-identity': true,
    'netbird-ip': '100.64.0.2',
    'fqdn': 'phone.netbird.cloud',
    'peers': [
      {
        'public-key': 'pk',
        'fqdn': 'peer.netbird.cloud',
        'ips': ['100.64.0.3'],
        'routes': ['10.0.0.0/24'],
        'connected': true,
      },
    ],
  };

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
      setups.add(Map<String, Object?>.from(arguments! as Map));
      return null;
    }
    if (method == CoreMethod.netbirdStatus) {
      return status;
    }
    if (method == CoreMethod.netbirdClear) {
      clears++;
      status['enabled'] = false;
      status['running'] = false;
      status['connected'] = false;
      status['has-identity'] = false;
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
        profilesProvider.overrideWith(TestProfiles.new),
        coreHandlerProvider.overrideWithValue(CoreController.scoped(core)),
      ],
    );
    globalState.container = container;
    container.listen(netBirdSettingProvider, (_, _) {});
    container.read(viewSizeProvider.notifier).value = const Size(1000, 1400);
    container.read(netBirdSettingProvider.notifier).value = const NetBirdProps(
      enable: true,
      managementUrl: 'https://api.netbird.io',
      deviceName: 'Pixel',
    );
  });

  tearDown(() => container.dispose());

  Future<void> pumpView(WidgetTester tester) async {
    tester.view.physicalSize = const Size(1000, 1400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(
      UncontrolledProviderScope(
        container: container,
        child: const TestApp(child: NetBirdView()),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('shows status, fields and toggle', (tester) async {
    await pumpView(tester);

    expect(find.text(currentAppLocalizations.enableNetBird), findsOneWidget);
    expect(find.text(currentAppLocalizations.netBirdInbound), findsOneWidget);
    expect(
      find.text(currentAppLocalizations.netBirdInboundSubtitle),
      findsOneWidget,
    );
    expect(
      find.text(currentAppLocalizations.netBirdClearCredentials),
      findsOneWidget,
    );
    expect(
      find.text(currentAppLocalizations.netBirdManagementUrl),
      findsOneWidget,
    );
    expect(
      find.text(currentAppLocalizations.netBirdDeviceName),
      findsOneWidget,
    );
    expect(find.text(currentAppLocalizations.netBirdSetupKey), findsOneWidget);
    expect(find.text('https://api.netbird.io'), findsOneWidget);
    expect(find.text('Pixel'), findsOneWidget);
    expect(find.text(currentAppLocalizations.connected), findsOneWidget);
    expect(find.textContaining('100.64.0.2'), findsOneWidget);
  });

  testWidgets('saving a setup key writes secure storage and syncs', (
    tester,
  ) async {
    await pumpView(tester);

    await tester.tap(find.text(currentAppLocalizations.netBirdSetupKey));
    await tester.pumpAndSettle();
    expect(find.byType(InputDialog), findsOneWidget);

    await tester.enterText(find.byType(TextFormField), 'view-setup-key');
    await tester.tap(
      find.widgetWithText(TextButton, currentAppLocalizations.submit),
    );
    await tester.pumpAndSettle();
    await container.read(netBirdControllerProvider.notifier).syncToCore();

    expect(
      await container
          .read(netBirdSecureStorageProvider)
          .read(key: netBirdSetupKeyStorageKey),
      'view-setup-key',
    );
    expect(core.setups.last['setup-key'], 'view-setup-key');
    expect(core.setups.last['enabled'], isTrue);
    expect(
      find.text(currentAppLocalizations.netBirdSetupKeyConfigured),
      findsOneWidget,
    );
  });

  testWidgets('the enable toggle persists and syncs', (tester) async {
    await pumpView(tester);

    await tester.tap(find.byType(Switch).at(0));
    await tester.pumpAndSettle();
    expect(container.read(netBirdSettingProvider).enable, isFalse);

    await tester.tap(find.byType(Switch).at(0));
    await tester.pumpAndSettle();
    expect(container.read(netBirdSettingProvider).enable, isTrue);
  });

  testWidgets('clearing credentials confirms and calls the core', (
    tester,
  ) async {
    await pumpView(tester);

    await tester.tap(
      find.text(currentAppLocalizations.netBirdClearCredentials),
    );
    await tester.pumpAndSettle();
    expect(
      find.text(currentAppLocalizations.netBirdClearCredentialsConfirm),
      findsOneWidget,
    );
    await tester.tap(find.text(currentAppLocalizations.delete));
    await tester.pumpAndSettle();

    expect(core.clears, 1);
    expect(container.read(netBirdSettingProvider).enable, isFalse);
    expect(
      container.read(netBirdControllerProvider).status?.hasIdentity,
      isFalse,
    );
    expect(
      find.text(currentAppLocalizations.netBirdClearCredentials),
      findsNothing,
    );
  });

  testWidgets('the inbound toggle persists and syncs', (tester) async {
    await pumpView(tester);

    expect(container.read(netBirdSettingProvider).inbound, isTrue);
    await tester.tap(find.byType(Switch).at(1));
    await tester.pumpAndSettle();
    expect(container.read(netBirdSettingProvider).inbound, isFalse);

    await tester.tap(find.byType(Switch).at(1));
    await tester.pumpAndSettle();
    expect(container.read(netBirdSettingProvider).inbound, isTrue);
  });
}
