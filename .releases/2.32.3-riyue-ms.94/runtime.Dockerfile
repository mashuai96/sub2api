FROM riyue/sub2api:2.32.1-ms.92-r2
ENV DATABASE_MIGRATION_MODE=validate
LABEL org.opencontainers.image.version="2.32.3-riyue-ms.94"
LABEL org.opencontainers.image.revision="47badae484f529d2b49813282503f13355edbff3"
LABEL org.opencontainers.image.source="https://github.com/mashuai96/sub2api"
LABEL io.riyue.sub-ms.upstream-revision="a2f36b52dff6d5e4438980a2de3eb75400e255e2"
LABEL io.riyue.sub-ms.source-manifest-sha256="9c00a4168ca607c8936ef3564c11eb5abb80d8c029ab657f5b1cb11ec1e53522"
COPY --chown=1000:1000 sub2api /app/sub2api
COPY --chown=1000:1000 resources /app/resources
COPY THIRD_PARTY_NOTICES.md /app/THIRD_PARTY_NOTICES.md
COPY BEpusdt-GPL-3.0.txt /app/LICENSES/BEpusdt-GPL-3.0.txt
COPY --chmod=755 docker-entrypoint.sh /app/docker-entrypoint.sh
ENTRYPOINT ["/app/docker-entrypoint.sh"]
CMD ["/app/sub2api"]
