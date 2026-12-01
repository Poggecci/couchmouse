package main

import (
	"net/netip"
	"slices"
	"testing"
)

func TestNetworkAddressesPreferPhysicalLANOverVirtualDefaultRoute(t *testing.T) {
	addresses := orderNetworkAddresses([]networkAddress{
		{label: "VPN", ip: netip.MustParseAddr("10.10.0.2"), preferredRoute: true},
		{label: "Ethernet", ip: netip.MustParseAddr("192.168.1.33"), hardware: true},
		{label: "Virtual bridge", ip: netip.MustParseAddr("172.22.32.1")},
	})
	got := []string{addresses[0].label, addresses[1].label, addresses[2].label}
	if !slices.Equal(got, []string{"Ethernet", "VPN", "Virtual bridge"}) || !addresses[3].ip.IsLoopback() {
		t.Fatalf("unexpected network order: %v", addresses)
	}
}
