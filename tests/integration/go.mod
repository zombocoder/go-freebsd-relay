module github.com/zombocoder/go-freebsd-relay/tests/integration

go 1.22

require (
	github.com/zombocoder/go-freebsd-ifc v1.3.0
	github.com/zombocoder/go-freebsd-pf v0.10.0
	github.com/zombocoder/go-freebsd-relay v0.0.0
)

replace github.com/zombocoder/go-freebsd-relay => ../..
