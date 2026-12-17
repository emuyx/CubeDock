module github.com/emuyx/cubedock

go 1.26.0

toolchain go1.27.5

require (
	github.com/Happy2018new/nemc-tan-lobby-solver v0.2.8
	github.com/df-mc/jsonc v1.0.5
	github.com/google/uuid v1.6.0
	github.com/pion/logging v0.2.4
	github.com/sandertv/go-raknet v1.15.2
	golang.org/x/crypto v0.60.0
	golang.org/x/sys v0.50.0
	golang.org/x/term v0.48.0
	golang.org/x/text v0.44.0
)

require (
	github.com/coreos/go-oidc/v3 v3.17.0 // indirect
	github.com/df-mc/go-playfab v1.0.0 // indirect
	github.com/df-mc/go-xsapi v1.0.1 // indirect
	github.com/go-jose/go-jose/v4 v4.1.6 // indirect
	github.com/pion/transport/v5 v5.0.0 // indirect
	github.com/sandertv/gophertunnel v1.53.0 // indirect
	golang.org/x/mobile v0.0.0-20261202152028-1141fba19917 // indirect
	golang.org/x/mod v0.43.0 // indirect
	golang.org/x/oauth2 v0.28.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/tools v0.53.0 // indirect
)

require (
	github.com/coder/websocket v1.8.14 // indirect
	github.com/database64128/chacha8-go v0.0.0-20250815115417-e0f2726d8bd0
	github.com/emuyx/cubedock/limbo v0.0.0
	github.com/go-gl/mathgl v1.2.0 // indirect
	github.com/golang/snappy v1.0.0 // indirect
	github.com/klauspost/compress v1.20.2 // indirect
	github.com/pion/dtls/v3 v3.1.14 // indirect
	github.com/pion/ice/v4 v4.0.10 // indirect
	github.com/pion/interceptor v0.1.40 // indirect
	github.com/pion/mdns/v2 v2.0.7 // indirect
	github.com/pion/randutil v0.1.0 // indirect
	github.com/pion/rtcp v1.2.15 // indirect
	github.com/pion/rtp v1.8.21 // indirect
	github.com/pion/sdp/v3 v3.0.15 // indirect
	github.com/pion/srtp/v3 v3.0.7 // indirect
	github.com/pion/stun/v3 v3.1.5 // indirect
	github.com/pion/transport/v3 v3.0.7 // indirect
	github.com/pion/transport/v4 v4.0.2 // indirect
	github.com/pion/turn/v4 v4.1.1 // indirect
	github.com/ugorji/go/codec v1.3.0 // indirect
	github.com/wlynxg/anet v0.0.5 // indirect
	golang.org/x/net v0.64.0 // indirect
)

replace github.com/Happy2018new/nemc-tan-lobby-solver => ./vendor-src/nemc-tan-lobby-solver

replace github.com/emuyx/cubedock/limbo => ./limbo

replace github.com/sandertv/gophertunnel => ./limbo/third_party/gophertunnel

tool golang.org/x/mobile/cmd/gobind
