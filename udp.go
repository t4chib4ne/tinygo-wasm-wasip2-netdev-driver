package main

import "github.com/t4chib4ne/tinygo-wasm-wasip2-netdev-driver/internal/wasi/sockets/udp"

type udpSocket struct {
	sock udp.UDPSocket
}
