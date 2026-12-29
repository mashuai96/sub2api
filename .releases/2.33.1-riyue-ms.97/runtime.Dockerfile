FROM ghcr.io/ranxi2001/sub2api@sha256:80a0502fd5f6ae034f6e70dd73ace224e197402c8075cd2b5ba00d2f2e47a132
ENV DATABASE_MIGRATION_MODE=validate
LABEL org.opencontainers.image.version="2.33.1-riyue-ms.97"
LABEL org.opencontainers.image.revision="6fcc719e8337a76d2fcfefaebf53f8440ce9990b"
LABEL org.opencontainers.image.source="https://github.com/mashuai96/sub2api"
LABEL io.riyue.sub-ms.upstream-revision="e0ac1f767652dfa8f7f0ff77ee9e93604ff755a5"
LABEL io.riyue.sub-ms.source-manifest-sha256="000e72771040db5b0d4e8ab881e744dd87f12104cc2a101fb1b3af1d49725810"
LABEL subms97.release="1"
COPY --chown=1000:1000 sub2api /app/sub2api
COPY --chown=1000:1000 resources /app/resources
COPY THIRD_PARTY_NOTICES.md /app/THIRD_PARTY_NOTICES.md
COPY LICENSES /app/LICENSES
COPY --chmod=755 docker-entrypoint.sh /app/docker-entrypoint.sh
ENTRYPOINT ["/app/docker-entrypoint.sh"]
CMD ["/app/sub2api"]
