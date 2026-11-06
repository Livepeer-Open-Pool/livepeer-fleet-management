# The local stack's stand-in for the HTTPS proxy in front of the node, built
# from tools/cmd/tlsproxy.
FROM golang:1.27.2-alpine AS build
WORKDIR /src/tools
COPY tools/go.mod tools/go.sum ./
RUN go mod download
COPY tools/ ./
RUN CGO_ENABLED=0 GOWORK=off go build -trimpath -o /tlsproxy ./cmd/tlsproxy

FROM alpine:3.24.3
COPY --from=build /tlsproxy /usr/local/bin/tlsproxy
USER 65532:65532
EXPOSE 8443
ENTRYPOINT ["/usr/local/bin/tlsproxy"]
