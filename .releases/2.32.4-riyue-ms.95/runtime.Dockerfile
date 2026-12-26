FROM ghcr.io/ranxi2001/sub2api@sha256:80a0502fd5f6ae034f6e70dd73ace224e197402c8075cd2b5ba00d2f2e47a132
ENV DATABASE_MIGRATION_MODE=validate
LABEL org.opencontainers.image.version="2.32.4-riyue-ms.95"
LABEL org.opencontainers.image.revision="fa574359e26cc6e6dd562c4fe5316b5e1b56cb4a"
LABEL org.opencontainers.image.source="https://github.com/mashuai96/sub2api"
LABEL io.riyue.sub-ms.upstream-revision="7a7f5227413ca4802d6cf4843235ec1bfe5251ab"
LABEL io.riyue.sub-ms.source-manifest-sha256="b6bccf5d9ab6d8895d83e07a51bb4f1fe2e1404f70265b965d4545f1a1812c62"
LABEL io.riyue.sub-ms.ms94-coexistence="true"
LABEL subms95.release="1"
COPY --chown=1000:1000 sub2api /app/sub2api
COPY --chown=1000:1000 resources /app/resources
COPY THIRD_PARTY_NOTICES.md /app/THIRD_PARTY_NOTICES.md
COPY BEpusdt-GPL-3.0.txt /app/LICENSES/BEpusdt-GPL-3.0.txt
COPY --chmod=755 docker-entrypoint.sh /app/docker-entrypoint.sh
ENTRYPOINT ["/app/docker-entrypoint.sh"]
CMD ["/app/sub2api"]
