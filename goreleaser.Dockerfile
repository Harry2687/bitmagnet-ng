FROM alpine:3.25

LABEL org.opencontainers.image.source="https://github.com/bitmagnet-ng/bitmagnet-ng"
LABEL org.opencontainers.image.licenses="MIT"
LABEL org.opencontainers.image.base.name="alpine:3.24"

RUN apk --no-cache add ca-certificates curl tzdata iproute2-ss \
    && addgroup -g 1000 -S bitmagnet \
    && adduser -u 1000 -S -G bitmagnet -h /home/bitmagnet bitmagnet \
    && mkdir -p /home/bitmagnet/.config/bitmagnet /home/bitmagnet/.local/share/bitmagnet \
    && chown -R bitmagnet:bitmagnet /home/bitmagnet

COPY bitmagnet /usr/local/bin/bitmagnet

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD ["curl", "-fsS", "http://127.0.0.1:3333/status"]

ENTRYPOINT ["/usr/local/bin/bitmagnet"]
