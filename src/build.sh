#!/bin/sh
# Run inside src on Linux with Go 1.25+ and Zig 0.14.1 on PATH.
set -eu
out=../plugin/rabello-multistream/bin/64bit
mkdir -p "$out"
go test -buildvcs=false ./...
g++ -std=c++17 -O2 -o /tmp/rabello-testes testes/motor.cpp
/tmp/rabello-testes
GOOS=windows GOARCH=amd64 go vet -buildvcs=false ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-s -w" -o "$out/RabelloHost.exe" .
zig c++ -target x86_64-windows-gnu -std=c++17 -O2 -shared -fno-exceptions -fno-rtti -nostdlib++ -s native/plugin.cpp -o "$out/rabello-multistream.dll" -luser32 -lkernel32
rm -f "$out/plugin.lib"
