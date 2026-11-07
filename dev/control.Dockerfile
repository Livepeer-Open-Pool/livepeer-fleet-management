# Fleet control for the local stack and the contract test, built from
# fleet/cmd/fleet-control. SQLite is in pure Go, so the build needs no cgo.
FROM golang:1.27.2-alpine AS build
# The fleet module requires contracts through a replace to ../contracts.
COPY contracts/ /src/contracts/
WORKDIR /src/fleet
COPY fleet/go.mod fleet/go.sum ./
RUN go mod download
COPY fleet/ ./
RUN CGO_ENABLED=0 GOWORK=off go build -trimpath -o /fleet-control ./cmd/fleet-control

FROM alpine:3.24.3
COPY --from=build /fleet-control /usr/local/bin/fleet-control
# Its database lives here; a volume mounted on it starts with this owner.
RUN install -d -o 65532 -g 65532 -m 0700 /var/lib/fleet-control
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=2s --timeout=2s --retries=15 CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/fleet-control"]
