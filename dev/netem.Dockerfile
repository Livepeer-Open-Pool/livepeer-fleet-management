# Packet loss for make load (tools/cmd/load): tc and netem, which the load
# test runs in an agent's network namespace, with NET_ADMIN, to make its link
# to the relay lose packets.
FROM alpine:3.24.3
RUN apk add --no-cache iproute2
