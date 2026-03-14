package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"time"

	"github.com/t4chib4ne/tinygo-wasm-wasip2-netdev-driver/eventloop"
	instancenetwork "github.com/t4chib4ne/tinygo-wasm-wasip2-netdev-driver/internal/wasi/sockets/instance-network"
	ipnamelookup "github.com/t4chib4ne/tinygo-wasm-wasip2-netdev-driver/internal/wasi/sockets/ip-name-lookup"
	"github.com/t4chib4ne/tinygo-wasm-wasip2-netdev-driver/internal/wasi/sockets/network"
	tcpcreatesocket "github.com/t4chib4ne/tinygo-wasm-wasip2-netdev-driver/internal/wasi/sockets/tcp-create-socket"
	udpcreatesocket "github.com/t4chib4ne/tinygo-wasm-wasip2-netdev-driver/internal/wasi/sockets/udp-create-socket"
	tinygonetdev "tinygo.org/x/drivers/netdev"
)

type wasiProto int

const (
	TCP wasiProto = iota
	UDP
)

type netdev struct {
	net            instancenetwork.Network
	basefd, nextfd int
	sockets        map[int]socket
	eloop          eventloop.EventLoop
}

type socket interface {
	Kind() wasiProto
	Bind(network.Network, netip.AddrPort) error
	Connect(net network.Network, ip network.IPSocketAddress) error
	Listen() error
	Accept() (socket, network.IPSocketAddress, error)
	Send([]byte) (int, error)
	Recv([]byte) (int, error)
	Close() error
	Drop()
}

func New() *netdev {
	eloop := eventloop.New()
	eloop.Start()
	return &netdev{net: instancenetwork.InstanceNetwork(), basefd: 10, sockets: make(map[int]socket), eloop: eloop}
}

func (nd *netdev) GetHostByName(name string) (addr netip.Addr, err error) {
	// required by tinygo
	if addr, err := netip.ParseAddr(name); err == nil { // Good Branch!
		if addr.Is4() {
			return addr, nil
		}
		log.Println("IPv6 is not supported")
		return addr, fmt.Errorf("%w: IPv6 is not supported", tinygonetdev.ErrNotSupported)
	}

	res := ipnamelookup.ResolveAddresses(nd.net, name)
	if res.IsErr() {
		return addr, tinygoErrFrom(*res.Err(), "resolve-addresses")
	}

	addrStream := res.OK()
	defer addrStream.ResourceDrop()
	<-nd.eloop.Block(addrStream.Subscribe())

	for {
		addrRes := addrStream.ResolveNextAddress()
		if addrRes.IsErr() {
			return addr, tinygoErrFrom(*addrRes.Err(), "resolve-next-address")
		}

		addrOpt := addrRes.OK()
		if addrOpt.None() {
			break
		}

		if ipv4 := addrOpt.Some().IPv4(); ipv4 != nil {
			return netip.AddrFrom4([4]byte{ipv4[0], ipv4[1], ipv4[2], ipv4[3]}), nil
		}
	}

	return addr, tinygonetdev.ErrHostUnknown
}

func (nd *netdev) Addr() (netip.Addr, error) {
	panic("netdev.Addr not implemented")
}

func (nd *netdev) getNextfd() int {
	defer func() {
		nd.nextfd++
	}()

	log.Printf("New fd: %d\n", nd.basefd+nd.nextfd)
	return nd.basefd + nd.nextfd
}

func (nd *netdev) Socket(domain int, stype int, protocol int) (int, error) {
	log.Println("Socket called")

	var (
		wasiDomain tcpcreatesocket.IPAddressFamily
		wasiProto  wasiProto
	)

	// select Addr family
	if domain == tinygonetdev.AF_INET {
		wasiDomain = network.IPAddressFamilyIPv4
	} else {
		return -1, tinygonetdev.ErrFamilyNotSupported
	}

	// select proto
	if protocol == 0 {
		switch stype {
		case tinygonetdev.SOCK_STREAM:
			wasiProto = TCP
		case tinygonetdev.SOCK_DGRAM:
			wasiProto = UDP
		default:
			return -1, tinygonetdev.ErrProtocolNotSupported
		}
	} else {
		if protocol == tinygonetdev.IPPROTO_TCP && stype == tinygonetdev.SOCK_STREAM {
			wasiProto = TCP
		} else if protocol == tinygonetdev.IPPROTO_UDP && stype == tinygonetdev.SOCK_DGRAM {
			wasiProto = UDP
		} else {
			return -1, tinygonetdev.ErrProtocolNotSupported
		}
	}

	var (
		wasiErrCode network.ErrorCode
		ndSocket    socket
	)
	switch wasiProto {
	case TCP:
		sock, errno, isErr := tcpcreatesocket.CreateTCPSocket(wasiDomain).Result()
		if isErr {
			wasiErrCode = errno
			break
		}
		ndSocket = &tcpSocket{sock: sock, eloop: nd.eloop}
	case UDP:
		sock, errno, isErr := udpcreatesocket.CreateUDPSocket(wasiDomain).Result()
		if isErr {
			wasiErrCode = errno
			break
		}
		_ = &udpSocket{sock: sock}
	default:
		panic("this is a bug")
	}

	if ndSocket != nil {
		fd := nd.getNextfd()
		nd.sockets[fd] = ndSocket
		return fd, nil
	}

	return -1, tinygoErrFrom(wasiErrCode, "create-socket")
}

func (nd *netdev) Bind(sockfd int, ip netip.AddrPort) error {
	log.Println("Bind called")

	sock, ok := nd.sockets[sockfd]
	if !ok {
		return tinygonetdev.ErrInvalidSocketFd
	}

	return sock.Bind(nd.net, ip)
}

// Guess string is for TLS?
func (nd *netdev) Connect(sockfd int, _ string, ip netip.AddrPort) error {
	log.Println("Connect called")

	sock, ok := nd.sockets[sockfd]
	if !ok {
		return tinygonetdev.ErrInvalidSocketFd
	}

	if ip.Addr().Is6() {
		log.Println("IPv6 is not supported")
		return fmt.Errorf("%w: IPv6 is not supported", tinygonetdev.ErrNotSupported)
	}

	return sock.Connect(nd.net, network.IPSocketAddressIPv4(network.IPv4SocketAddress{Address: ip.Addr().As4(), Port: ip.Port()}))
}

// Don't know what the int is for ...
func (nd *netdev) Listen(sockfd int, _ int) error {
	log.Println("Listen called")

	sock, ok := nd.sockets[sockfd]
	if !ok {
		return tinygonetdev.ErrInvalidSocketFd
	}

	return sock.Listen()
}

// The returned Addr is not in accept(2) ... don't know what it is for
func (nd *netdev) Accept(sockfd int) (int, netip.AddrPort, error) {
	log.Printf("Accept called: %d\n", sockfd)

	sock, ok := nd.sockets[sockfd]
	if !ok {
		return -1, netip.AddrPort{}, tinygonetdev.ErrInvalidSocketFd
	}

	newSock, wasiIp, err := sock.Accept()
	if err != nil {
		log.Println("Accept returned, bad:", err)
		return -1, netip.AddrPort{}, err
	}
	log.Println("Acceot returned, good")

	ip, err := addrPortFrom(wasiIp)
	if err != nil {
		return -1, netip.AddrPort{}, err
	}

	fd := nd.getNextfd()
	nd.sockets[fd] = newSock
	return fd, ip, nil
}

// We don't talk to the kernel so no flags
func (nd *netdev) Send(sockfd int, buf []byte, _ int, deadline time.Time) (int, error) {
	log.Println("Send called")

	var (
		ctx, cancel = context.WithCancel(context.TODO())
		n           int
		err         error
	)

	sock, ok := nd.sockets[sockfd]
	if !ok {
		return -1, tinygonetdev.ErrInvalidSocketFd
	}

	if !deadline.IsZero() {
		ctx, cancel = context.WithDeadline(ctx, deadline)
	}

	go func() {
		n, err = sock.Send(buf)
		cancel()
	}()

	<-ctx.Done()

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return -1, tinygonetdev.ErrTimeout
	}

	if err != nil {
		return -1, err
	}

	return n, err
}

func (nd *netdev) Recv(sockfd int, buf []byte, _ int, deadline time.Time) (int, error) {
	log.Println("Recv called")

	var (
		ctx, cancel = context.WithCancel(context.TODO())
		n           int
		err         error
	)

	sock, ok := nd.sockets[sockfd]
	if !ok {
		return -1, tinygonetdev.ErrInvalidSocketFd
	}

	if !deadline.IsZero() {
		ctx, cancel = context.WithDeadline(ctx, deadline)
	}

	go func() {
		n, err = sock.Recv(buf)
		cancel()
	}()

	<-ctx.Done()

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return -1, tinygonetdev.ErrTimeout
	}

	if err != nil {
		return -1, err
	}

	return n, err
}

func (nd *netdev) Close(sockfd int) error {
	log.Println("Close called")

	sock, ok := nd.sockets[sockfd]
	if !ok {
		return tinygonetdev.ErrInvalidSocketFd
	}

	defer sock.Drop()
	delete(nd.sockets, sockfd)
	return sock.Close()
}

func (nd *netdev) SetSockOpt(sockfd, level, opt int, value any) error {
	log.Println("SetSockOpt called")

	sock, ok := nd.sockets[sockfd]
	if !ok {
		return tinygonetdev.ErrInvalidSocketFd
	}

	if level != tinygonetdev.SOL_TCP || opt != tinygonetdev.TCP_KEEPINTVL {
		log.Println("Only TCP keepalive interval is supported")
		return fmt.Errorf("%w: only TCP keepalive interval is supported", tinygonetdev.ErrNotSupported)
	}

	if sock.Kind() != TCP {
		log.Println("Socket must use TCP")
		return fmt.Errorf("%w: sockfd %d is not a TCP socket", tinygonetdev.ErrNotSupported, sockfd)
	}

	duration, ok := value.(time.Duration)
	if !ok {
		return fmt.Errorf("expected time.Duration got: %t", value)
	}

	return sock.(*tcpSocket).SetKeepAliveInterval(duration)
}
