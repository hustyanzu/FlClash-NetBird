package netbird

import (
	"net/netip"
	"reflect"
	"testing"

	mgmProto "github.com/netbirdio/netbird/shared/management/proto"
)

func TestBuildTargetsFromRuntimeState(t *testing.T) {
	status := Status{
		NetBirdIP:   "100.64.0.10",
		NetBirdIPv6: "fd00::10",
		FQDN:        "self.netbird.test",
		Routes:      []netip.Prefix{netip.MustParsePrefix("10.20.0.0/16")},
		Domains:     []string{"internal.example.com", "*.internal.example.com"},
		Peers: []PeerStatus{{
			FQDN:   "peer-a.netbird.test",
			IPs:    []netip.Addr{netip.MustParseAddr("100.64.0.11")},
			Routes: []netip.Prefix{netip.MustParsePrefix("10.30.0.0/24")},
		}},
	}
	syncResp := &mgmProto.SyncResponse{
		NetworkMap: &mgmProto.NetworkMap{
			PeerConfig: &mgmProto.PeerConfig{
				Address: "100.64.0.10/16",
				Fqdn:    "self.netbird.test",
			},
			Routes: []*mgmProto.Route{{
				Network: "172.16.0.0/12",
				Domains: []string{"route.example.com"},
			}},
			RemotePeers: []*mgmProto.RemotePeerConfig{{
				Fqdn:       "peer-b.netbird.test",
				AllowedIps: []string{"100.64.0.12/32", "10.40.0.0/24"},
			}},
			DNSConfig: &mgmProto.DNSConfig{
				NameServerGroups: []*mgmProto.NameServerGroup{{
					Domains: []string{"dns.example.com", "internal.example.com"},
				}},
				CustomZones: []*mgmProto.CustomZone{{Domain: "zone.example.com"}},
			},
		},
	}
	targets := buildTargets(status, syncResp)
	wantPrefixes := []netip.Prefix{
		netip.MustParsePrefix("10.20.0.0/16"),
		netip.MustParsePrefix("10.30.0.0/24"),
		netip.MustParsePrefix("10.40.0.0/24"),
		netip.MustParsePrefix("100.64.0.0/16"),
		netip.MustParsePrefix("100.64.0.10/32"),
		netip.MustParsePrefix("100.64.0.11/32"),
		netip.MustParsePrefix("100.64.0.12/32"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("fd00::10/128"),
	}
	if !reflect.DeepEqual(targets.Prefixes, wantPrefixes) {
		t.Fatalf("prefixes = %v, want %v", targets.Prefixes, wantPrefixes)
	}
	wantDomains := []string{"dns.example.com", "internal.example.com", "route.example.com", "zone.example.com"}
	if !reflect.DeepEqual(targets.Domains, wantDomains) {
		t.Fatalf("domains = %v, want %v", targets.Domains, wantDomains)
	}
	wantExact := []string{"peer-a.netbird.test", "peer-b.netbird.test", "self.netbird.test"}
	if !reflect.DeepEqual(targets.ExactDomains, wantExact) {
		t.Fatalf("exact domains = %v, want %v", targets.ExactDomains, wantExact)
	}
}
