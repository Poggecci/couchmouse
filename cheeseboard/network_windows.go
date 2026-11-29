package main

import (
	"cmp"
	"net"
	"net/netip"
	"slices"

	"golang.org/x/sys/windows"
)

type networkAddress struct {
	label          string
	ip             netip.Addr
	hardware       bool
	preferredRoute bool
}

func networkAddresses() []networkAddress {
	const hardwareInterface = 1 << 0
	var defaultInterface uint32
	// Ask Windows which interface it would route through. This sends no traffic.
	_ = windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: [4]byte{1, 1, 1, 1}}, &defaultInterface)

	var addresses []networkAddress
	interfaces, _ := net.Interfaces()
	for _, adapter := range interfaces {
		if adapter.Flags&net.FlagUp == 0 || adapter.Flags&net.FlagLoopback != 0 {
			continue
		}
		info := windows.MibIfRow2{InterfaceIndex: uint32(adapter.Index)}
		err := windows.GetIfEntry2Ex(windows.MibIfEntryNormalWithoutStatistics, &info)
		hardwareLAN := err == nil && info.InterfaceAndOperStatusFlags&hardwareInterface != 0 &&
			(info.Type == windows.IF_TYPE_ETHERNET_CSMACD || info.Type == windows.IF_TYPE_IEEE80211)
		assigned, _ := adapter.Addrs()
		for _, address := range assigned {
			prefix, err := netip.ParsePrefix(address.String())
			if err != nil || !prefix.Addr().Is4() || !prefix.Addr().IsPrivate() {
				continue
			}
			ip := prefix.Addr()
			addresses = append(addresses, networkAddress{
				label:          adapter.Name + " (" + ip.String() + ")",
				ip:             ip,
				hardware:       hardwareLAN,
				preferredRoute: uint32(adapter.Index) == defaultInterface,
			})
		}
	}
	return orderNetworkAddresses(addresses)
}

func orderNetworkAddresses(addresses []networkAddress) []networkAddress {
	priority := func(address networkAddress) int {
		score := 0
		if !address.hardware {
			score += 2
		}
		if !address.preferredRoute {
			score++
		}
		return score
	}
	slices.SortStableFunc(addresses, func(a, b networkAddress) int {
		return cmp.Compare(priority(a), priority(b))
	})
	return append(addresses, networkAddress{
		label: "Desktop-only test (127.0.0.1)",
		ip:    netip.AddrFrom4([4]byte{127, 0, 0, 1}),
	})
}
