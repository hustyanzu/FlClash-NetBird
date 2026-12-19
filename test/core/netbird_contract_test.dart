import 'package:fl_clash/core/desktop/model.dart';
import 'package:fl_clash/core/interface.dart';
import 'package:fl_clash/core/method.dart';
import 'package:fl_clash/core/spill.dart';
import 'package:flutter_test/flutter_test.dart';

class _RecordingCore extends CoreHandlerInterface {
  final calls = <(CoreMethod, Object?)>[];
  Object? status;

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
    calls.add((method, arguments));
    return method == CoreMethod.netbirdStatus ? status : null;
  }
}

const _result = CoreLifecycleResult(
  revision: 1,
  outcome: CoreLifecycleOutcome.applied,
);

void main() {
  test('setupNetBird sends wire keys', () async {
    final core = _RecordingCore();

    await core.setupNetBird(
      enabled: true,
      managementUrl: 'https://api.netbird.io',
      deviceName: 'phone',
      setupKey: 'super-secret-setup-key',
      inbound: true,
    );

    expect(core.calls.single.$1, CoreMethod.netbirdSetup);
    expect(core.calls.single.$2, {
      'enabled': true,
      'management-url': 'https://api.netbird.io',
      'device-name': 'phone',
      'setup-key': 'super-secret-setup-key',
      'inbound': true,
    });
  });

  test('the setup key is redacted from call logs', () {
    final redacted = redactedCoreArguments(CoreMethod.netbirdSetup, {
      'enabled': true,
      'setup-key': 'super-secret-setup-key',
    });

    expect(redacted, {'enabled': true, 'setup-key': '***'});
    expect('$redacted', isNot(contains('super-secret-setup-key')));
  });

  test('clearNetBird sends the clear method', () async {
    final core = _RecordingCore();

    await core.clearNetBird();

    expect(core.calls.single.$1, CoreMethod.netbirdClear);
  });

  test('getNetBirdStatus parses the runtime status', () async {
    final core = _RecordingCore()
      ..status = {
        'enabled': true,
        'configured': true,
        'management-url': 'https://api.netbird.io',
        'device-name': 'phone',
        'running': true,
        'connected': true,
        'starting': false,
        'netbird-ip': '100.64.0.2',
        'netbird-ipv6': '',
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
        'routes': ['10.0.0.0/24'],
        'domains': ['internal.example'],
        'target-prefixes': ['100.64.0.0/10', '10.0.0.0/24'],
        'has-identity': true,
        'error': '',
      };

    final status = await core.getNetBirdStatus();

    expect(core.calls.single.$1, CoreMethod.netbirdStatus);
    expect(status.enabled, isTrue);
    expect(status.connected, isTrue);
    expect(status.netBirdIp, '100.64.0.2');
    expect(status.peers.single.fqdn, 'peer.netbird.cloud');
    expect(status.peers.single.ips, ['100.64.0.3']);
    expect(status.connectedPeers, 1);
    expect(status.domains, ['internal.example']);
    expect(status.targetPrefixes, ['100.64.0.0/10', '10.0.0.0/24']);
    expect(status.hasIdentity, isTrue);
  });
}
