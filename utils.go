package main

import (
	"errors"
	"fmt"
	"log"
	"net/netip"
	"strings"

	"github.com/t4chib4ne/tinygo-wasm-wasip2-netdev-driver/internal/wasi/sockets/network"
	tinygonetdev "tinygo.org/x/drivers/netdev"
)

func tinygoErrFrom(errno network.ErrorCode, msg ...string) (err error) {
	switch errno {
	case network.ErrorCodeNotSupported:
		err = tinygonetdev.ErrNotSupported
	case network.ErrorCodeNameUnresolvable | network.ErrorCodePermanentResolverFailure | network.ErrorCodeTemporaryResolverFailure:
		err = tinygonetdev.ErrHostUnknown
	default:
		err = errors.New(errno.String())
	}

	if len(msg) == 0 {
		return err
	}

	return fmt.Errorf("%w: %s", err, strings.Join(msg, ": "))
}

func wasiAddrPortFrom(ip netip.AddrPort) (network.IPSocketAddress, error) {
	if ip.Addr().Is4() {
		return network.IPSocketAddressIPv4(network.IPv4SocketAddress{Port: ip.Port(), Address: ip.Addr().As4()}), nil
	}

	log.Printf("ErrNotSupported: %s: addr=%s port=%d\n", ip, ip.Addr(), ip.Port())
	return network.IPSocketAddress{}, tinygonetdev.ErrNotSupported
}

func addrPortFrom(wasiIp network.IPSocketAddress) (netip.AddrPort, error) {
	if wasiIp.IPv6() != nil {
		return netip.AddrPort{}, tinygonetdev.ErrNotSupported
	}

	ipv4 := wasiIp.IPv4()
	return netip.AddrPortFrom(netip.AddrFrom4(ipv4.Address), ipv4.Port), nil
}
