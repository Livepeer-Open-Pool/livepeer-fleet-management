# The local stack's stand-in app container, built from tools/cmd/fakeapp.
FROM golang:1.27.2-alpine AS build
WORKDIR /src/tools
COPY tools/go.mod tools/go.sum ./
RUN go mod download
COPY tools/ ./
RUN CGO_ENABLED=0 GOWORK=off go build -trimpath -o /fakeapp ./cmd/fakeapp

FROM alpine:3.24.3
COPY --from=build /fakeapp /usr/local/bin/fakeapp
USER 65532:65532
EXPOSE 9000
HEALTHCHECK --interval=2s --timeout=2s --retries=15 CMD wget -qO- http://127.0.0.1:9000/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/fakeapp"]
