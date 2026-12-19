class NetBirdPeerStatus {
  const NetBirdPeerStatus({
    required this.publicKey,
    required this.fqdn,
    required this.ips,
    required this.routes,
    required this.connected,
  });

  final String publicKey;
  final String fqdn;
  final List<String> ips;
  final List<String> routes;
  final bool connected;

  factory NetBirdPeerStatus.fromJson(Map<String, Object?> json) {
    return NetBirdPeerStatus(
      publicKey: json['public-key'] as String? ?? '',
      fqdn: json['fqdn'] as String? ?? '',
      ips: (json['ips'] as List? ?? const []).map((e) => '$e').toList(),
      routes: (json['routes'] as List? ?? const []).map((e) => '$e').toList(),
      connected: json['connected'] as bool? ?? false,
    );
  }
}

class NetBirdRuntimeStatus {
  const NetBirdRuntimeStatus({
    required this.enabled,
    required this.configured,
    required this.managementUrl,
    required this.deviceName,
    required this.running,
    required this.connected,
    required this.starting,
    required this.netBirdIp,
    required this.netBirdIpv6,
    required this.fqdn,
    required this.peers,
    required this.routes,
    required this.domains,
    required this.targetPrefixes,
    required this.hasIdentity,
    required this.error,
  });

  final bool enabled;
  final bool configured;
  final String managementUrl;
  final String deviceName;
  final bool running;
  final bool connected;
  final bool starting;
  final String netBirdIp;
  final String netBirdIpv6;
  final String fqdn;
  final List<NetBirdPeerStatus> peers;
  final List<String> routes;
  final List<String> domains;
  final List<String> targetPrefixes;
  final bool hasIdentity;
  final String error;

  int get connectedPeers => peers.where((peer) => peer.connected).length;

  factory NetBirdRuntimeStatus.fromJson(Map<String, Object?> json) {
    return NetBirdRuntimeStatus(
      enabled: json['enabled'] as bool? ?? false,
      configured: json['configured'] as bool? ?? false,
      managementUrl: json['management-url'] as String? ?? '',
      deviceName: json['device-name'] as String? ?? '',
      running: json['running'] as bool? ?? false,
      connected: json['connected'] as bool? ?? false,
      starting: json['starting'] as bool? ?? false,
      netBirdIp: json['netbird-ip'] as String? ?? '',
      netBirdIpv6: json['netbird-ipv6'] as String? ?? '',
      fqdn: json['fqdn'] as String? ?? '',
      peers: [
        for (final peer in json['peers'] as List? ?? const [])
          if (peer is Map)
            NetBirdPeerStatus.fromJson(Map<String, Object?>.from(peer)),
      ],
      routes: [
        for (final route in json['routes'] as List? ?? const []) '$route',
      ],
      domains: [
        for (final domain in json['domains'] as List? ?? const []) '$domain',
      ],
      targetPrefixes: [
        for (final prefix in json['target-prefixes'] as List? ?? const [])
          if ('$prefix'.isNotEmpty) '$prefix',
      ],
      hasIdentity: json['has-identity'] as bool? ?? false,
      error: json['error'] as String? ?? '',
    );
  }
}
