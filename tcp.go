package main

import (
	"errors"
	"net/netip"
	"time"

	"github.com/t4chib4ne/tinygo-wasm-wasip2-netdev-driver/eventloop"
	monotonicclock "github.com/t4chib4ne/tinygo-wasm-wasip2-netdev-driver/internal/wasi/clocks/monotonic-clock"
	"github.com/t4chib4ne/tinygo-wasm-wasip2-netdev-driver/internal/wasi/sockets/network"
	"github.com/t4chib4ne/tinygo-wasm-wasip2-netdev-driver/internal/wasi/sockets/tcp"
	"go.bytecodealliance.org/cm"
)

type tcpSocket struct {
	eloop eventloop.EventLoop
	sock  tcp.TCPSocket
	in    tcp.InputStream
	out   tcp.OutputStream
}

func (t *tcpSocket) Kind() wasiProto {
	return TCP
}

func (t *tcpSocket) Bind(net network.Network, ip netip.AddrPort) error {
	wasiIp, err := wasiAddrPortFrom(ip)
	if err != nil {
		return err
	}

	if _, errno, isErr := t.sock.StartBind(net, wasiIp).Result(); isErr {
		return tinygoErrFrom(errno, "start-bind")
	}

	<-t.eloop.Block(t.sock.Subscribe())

	if _, errno, isErr := t.sock.FinishBind().Result(); isErr {
		return tinygoErrFrom(errno, "finish-bind")
	}

	return nil
}

func (t *tcpSocket) Connect(net network.Network, ip network.IPSocketAddress) error {
	if _, errno, isErr := t.sock.StartConnect(net, ip).Result(); isErr {
		return tinygoErrFrom(errno, "start-connect")
	}

	<-t.eloop.Block(t.sock.Subscribe())

	steams, errno, isErr := t.sock.FinishConnect().Result()
	if isErr {
		return tinygoErrFrom(errno, "finish-connect")
	}

	t.in = steams.F0
	t.out = steams.F1

	return nil
}

func (t *tcpSocket) Listen() error {
	if _, errno, isErr := t.sock.StartListen().Result(); isErr {
		return tinygoErrFrom(errno, "start-listen")
	}

	<-t.eloop.Block(t.sock.Subscribe())

	if _, errno, isErr := t.sock.FinishListen().Result(); isErr {
		return tinygoErrFrom(errno, "finish-listen")
	}

	return nil
}

func (t *tcpSocket) Accept() (socket, network.IPSocketAddress, error) {
	for {
		conn, errno, isErr := t.sock.Accept().Result()
		if isErr && errno != network.ErrorCodeWouldBlock {
			return nil, network.IPSocketAddress{}, tinygoErrFrom(errno, "accept")
		}
		if isErr && errno == network.ErrorCodeWouldBlock {
			time.Sleep(time.Microsecond * 50)
			continue
		}

		remote, errno, isErr := conn.F0.RemoteAddress().Result()
		if isErr {
			return nil, network.IPSocketAddress{}, tinygoErrFrom(errno, "remote-addr")
		}

		return &tcpSocket{sock: conn.F0, in: conn.F1, out: conn.F2, eloop: t.eloop}, remote, nil
	}
}

func (t *tcpSocket) Send(buf []byte) (int, error) {
	var n int
	for {
		allowed, errno, isErr := t.out.CheckWrite().Result()
		if isErr {
			return 0, errors.New(errno.String())
		}

		if allowed == 0 {
			<-t.eloop.Block(t.out.Subscribe())
		} else {
			n = int(allowed)
			break
		}
	}

	if len(buf) < n {
		n = len(buf)
	}

	if _, errno, isErr := t.out.Write(cm.ToList(buf[:n])).Result(); isErr {
		return 0, errors.New(errno.String())
	}

	if _, errno, isErr := t.out.Flush().Result(); isErr {
		return 0, errors.New(errno.String())
	}

	<-t.eloop.Block(t.out.Subscribe())
	return n, nil
}

func (t *tcpSocket) Recv(buf []byte) (int, error) {
	bufU8, errno, isErr := t.in.Read(uint64(len(buf))).Result()
	if isErr {
		return 0, errors.New(errno.String())
	}

	return copy(buf, bufU8.Slice()), nil
}

func (t *tcpSocket) Close() error {
	_, errno, isErr := t.sock.Shutdown(tcp.ShutdownTypeBoth).Result()
	if isErr {
		return tinygoErrFrom(errno, "shutdown")
	}

	return nil
}

func (t *tcpSocket) Drop() {
	t.in.ResourceDrop()
	t.out.ResourceDrop()
	t.sock.ResourceDrop()
}

func (t *tcpSocket) SetKeepAliveInterval(duration time.Duration) error {
	_, errno, isErr := t.sock.SetKeepAliveInterval(monotonicclock.Duration(duration)).Result()
	if isErr {
		return tinygoErrFrom(errno, "set-keepalive-interval")
	}

	return nil
}
