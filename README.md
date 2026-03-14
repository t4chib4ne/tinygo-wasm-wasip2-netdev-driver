# tinygo-wasm-wasip2-netdev-driver

## What is this?

I wanted to try out WASM specifically WASIp2 with Go. I Tried to compile another project of mine but it needs to be able to listen for TCP connections. The TinyGo stdlib does not seem to provide a NetDev driver for WASM. Thus this is me trying to implement one. The code is very brittle and should not be used outside this test.

## Prerequisites

You need:

- TinyGo Compiler
- make
- WASM Package Tools or `wkg`
- wasmtime or a another WASIp2 compatible runtime

## Running

```shell
$ make
$ make run
```

Then try:

```shell
$ curl -X POST --data "Hello World!" http://127.0.0.1:8080/echo
```
