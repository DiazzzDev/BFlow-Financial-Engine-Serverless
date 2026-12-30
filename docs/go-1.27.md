# Go 1.27 adoption

The module targets `go 1.27` and pins `toolchain go1.27.5`. CI, CodeQL, deploy
builds, local test containers, parity containers, and the devcontainer use the
same minor/patch where the image supports it. The devcontainer registry does
not publish a `1-1.27-bookworm` tag; `1.27-bookworm` was checked with
`docker manifest inspect` and is the nearest available tag.

## Adopted

- `uuid.Parse` replaces the handwritten UUID syntax loop. The API still accepts
  only 36-character hyphenated UUIDs, in either hex case; alternate forms that
  the standard parser accepts remain rejected. No third-party UUID package was
  present in `go.mod` or Go source, so there was no external dependency to
  remove.
- JSON calls route through `internal/platform/jsonx`, backed by
  `encoding/json/v2`. Decoding uses v2's exact JSON field-name matching and
  rejects duplicate member names and invalid UTF-8. Encoding opts into the v1
  wire rules so existing field names, `omitempty`, and nil slice/map `null`
  values stay stable. Tests cover those bytes, exact keys, strict decoding, and
  concurrent use. This intentionally stops accepting case-mismatched input
  keys that v1 treated as matches.
- Generic `Codec.Marshal[T]`, `Codec.Unmarshal[T]`, `Codec.Decode[T]`, and
  package `Marshal[T]` keep JSON transformations typed at the shared boundary.
  No duplicate generic helpers were replaced, so no source-line saving is
  claimed. Go 1.27 permits promoted field selectors in struct literals, but no
  production model has an embedded struct that can be initialized this way
  without changing its shape. No embedded-field initializer was changed; zero
  lines are claimed as saved from that feature.
- Lambda archives build with `GOOS=linux GOARCH=arm64 CGO_ENABLED=0`,
  `-tags lambda.norpc`, `-trimpath`, and `-ldflags='-s -w'`. CI checks each ZIP's
  ELF machine field for AArch64 before upload/deploy.
- A concurrent codec test runs the `runtime/pprof` `goroutineleak` profile after
  workers finish. This detects a useful subset of permanently blocked
  goroutines; it cannot prove the absence of every possible goroutine leak.

## Evaluated, not enabled

Go 1.27's size-specialized allocations may improve allocation-heavy workloads,
but the release notes estimate about 1% overall and add roughly 60 KB to
binaries. No workload benchmark currently justifies changing compiler flags.
The SIMD packages remain experimental and have no measured hot path here.
Generic methods and the UUID/JSON standard packages were adopted because they
remove local boilerplate or support stricter parsing without adding a runtime
dependency.

## Formatting, lint, and concurrency follow-up

The git history has no separate gofmt or `go fix` commit. The Go 1.27.5
adoption is the existing large commit `27b5be0`; it includes mechanical
`jsonx` import rewrites, formatting/import grouping, standard UUID parsing,
and serialization compatibility tests. History remains unchanged. The
repository does not record a `go fix` run.

The old 75, 67, and 65 line reports referred to functions in
`wallet_invitation_email.go`, `authn/jwt.go`, and `apigw/dispatcher.go`.
`golangci.yml` configures `funlen` at 60 lines, but the former workflow used
`only-new-issues`, so baseline findings were hidden. The separate source size
script warns above 250 lines and fails above 300; it does not enforce a 60
line function limit. The selected functions were split into helpers without
changing their behavior. The full lint now runs without the baseline filter,
and `internal/archtest` enforces the 60-line function limit.

Concurrency tests use `pprof.Lookup("goroutineleak")` after `runtime.GC` and a
settling interval. The checks cover cross-wallet transfers, concurrent
recurring worker invocations, the batched effects dispatcher, concurrent
idempotency replay, concurrent Polar webhook delivery, and account-deletion
integration cases. `internal/archtest/stdlib_boundary_test.go` rejects direct
imports of `encoding/json` or `encoding/json/v2` outside
`internal/platform/jsonx`, and rejects third-party UUID packages in imports
and `go.mod`. The profile finds
goroutines that remain blocked after the test settles; it does not prove the
absence of every possible leak.
