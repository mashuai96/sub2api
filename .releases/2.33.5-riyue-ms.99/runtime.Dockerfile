FROM ghcr.io/ranxi2001/sub2api@sha256:80a0502fd5f6ae034f6e70dd73ace224e197402c8075cd2b5ba00d2f2e47a132
ENV DATABASE_MIGRATION_MODE=validate
LABEL org.opencontainers.image.version="2.33.5-riyue-ms.99"
LABEL org.opencontainers.image.revision="8a4502018551d4b7f2b87e1d145c7ca2b94d7829"
LABEL org.opencontainers.image.source="https://github.com/mashuai96/sub2api"
LABEL io.riyue.sub-ms.upstream-revision="9db97559364876de34bc6b5635017e0fcc770f14"
LABEL io.riyue.sub-ms.source-manifest-sha256="70b9170781a816385a8f7dca265cea4c08a6c743f78bd5cbcd81c9250e1aa4b3"
LABEL subms99.release="1"
COPY --chown=1000:1000 sub2api /app/sub2api
COPY --chown=1000:1000 resources /app/resources
COPY THIRD_PARTY_NOTICES.md /app/THIRD_PARTY_NOTICES.md
COPY LICENSES /app/LICENSES
COPY --chmod=755 docker-entrypoint.sh /app/docker-entrypoint.sh
ENTRYPOINT ["/app/docker-entrypoint.sh"]
CMD ["/app/sub2api"]
