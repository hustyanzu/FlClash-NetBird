// GENERATED CODE - DO NOT MODIFY BY HAND

part of '../netbird.dart';

// **************************************************************************
// RiverpodGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// ignore_for_file: type=lint, type=warning

@ProviderFor(netBirdSecureStorage)
final netBirdSecureStorageProvider = NetBirdSecureStorageProvider._();

final class NetBirdSecureStorageProvider
    extends
        $FunctionalProvider<
          FlutterSecureStorage,
          FlutterSecureStorage,
          FlutterSecureStorage
        >
    with $Provider<FlutterSecureStorage> {
  NetBirdSecureStorageProvider._()
    : super(
        from: null,
        argument: null,
        retry: null,
        name: r'netBirdSecureStorageProvider',
        isAutoDispose: false,
        dependencies: null,
        $allTransitiveDependencies: null,
      );

  @override
  String debugGetCreateSourceHash() => _$netBirdSecureStorageHash();

  @$internal
  @override
  $ProviderElement<FlutterSecureStorage> $createElement(
    $ProviderPointer pointer,
  ) => $ProviderElement(pointer);

  @override
  FlutterSecureStorage create(Ref ref) {
    return netBirdSecureStorage(ref);
  }

  /// {@macro riverpod.override_with_value}
  Override overrideWithValue(FlutterSecureStorage value) {
    return $ProviderOverride(
      origin: this,
      providerOverride: $SyncValueProvider<FlutterSecureStorage>(value),
    );
  }
}

String _$netBirdSecureStorageHash() =>
    r'4c4ff90c484134524d1b8a2ac0640d3b0c7f744c';

@ProviderFor(NetBirdController)
final netBirdControllerProvider = NetBirdControllerProvider._();

final class NetBirdControllerProvider
    extends $NotifierProvider<NetBirdController, NetBirdState> {
  NetBirdControllerProvider._()
    : super(
        from: null,
        argument: null,
        retry: null,
        name: r'netBirdControllerProvider',
        isAutoDispose: false,
        dependencies: null,
        $allTransitiveDependencies: null,
      );

  @override
  String debugGetCreateSourceHash() => _$netBirdControllerHash();

  @$internal
  @override
  NetBirdController create() => NetBirdController();

  /// {@macro riverpod.override_with_value}
  Override overrideWithValue(NetBirdState value) {
    return $ProviderOverride(
      origin: this,
      providerOverride: $SyncValueProvider<NetBirdState>(value),
    );
  }
}

String _$netBirdControllerHash() => r'3eb30ff9ebb19923d8712c410d205246610b6215';

abstract class _$NetBirdController extends $Notifier<NetBirdState> {
  NetBirdState build();
  @$mustCallSuper
  @override
  WhenComplete runBuild() {
    final ref = this.ref as $Ref<NetBirdState, NetBirdState>;
    final element =
        ref.element
            as $ClassProviderElement<
              AnyNotifier<NetBirdState, NetBirdState>,
              NetBirdState,
              Object?,
              Object?
            >;
    return element.handleCreate(ref, build);
  }
}
