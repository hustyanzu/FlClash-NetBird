package netbird

import (
	"net"
	"testing"
)

func TestInboundAuthorizerDefaultsToDeny(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	SetInboundAuthorizer(nil)
	t.Cleanup(func() { SetInboundAuthorizer(nil) })
	if allowInbound(6, client) {
		t.Fatal("missing authorizer allowed inbound")
	}
	SetInboundAuthorizer(func(int, string, string) bool { return true })
	if !allowInbound(6, client) {
		t.Fatal("authorizer allowed inbound but was denied")
	}
	SetInboundAuthorizer(func(int, string, string) bool { return false })
	if allowInbound(6, client) {
		t.Fatal("authorizer denied inbound but was allowed")
	}
}
