# The pool service, the redemption reader and the operator's CLI, for the
# local stack, built from pool/cmd. SQLite is in pure Go, so the build needs
# no cgo.
FROM golang:1.27.2-alpine AS build
# The pool module requires contracts through a replace to ../contracts.
COPY contracts/ /src/contracts/
WORKDIR /src/pool
COPY pool/go.mod pool/go.sum ./
RUN go mod download
COPY pool/ ./
RUN for cmd in pool pool-redemption-reader openpool; do \
      CGO_ENABLED=0 GOWORK=off go build -trimpath -o /out/$cmd ./cmd/$cmd || exit 1; \
    done

FROM alpine:3.24.3
COPY --from=build /out/ /usr/local/bin/
# The pool's database lives here; a volume mounted on it starts with this owner.
RUN install -d -o 65532 -g 65532 -m 0700 /var/lib/pool
USER 65532:65532
EXPOSE 8090
ENTRYPOINT ["/usr/local/bin/pool"]
