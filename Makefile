all: build

build:
	wkg wit fetch
	go tool wit-bindgen-go generate --world main --out internal wit
	tinygo build -target=wasip2 -o main.wasm --wit-package wit --wit-world main .

run:
	wasmtime -S inherit-network=y -S allow-ip-name-lookup=y -S tcp=y main.wasm
