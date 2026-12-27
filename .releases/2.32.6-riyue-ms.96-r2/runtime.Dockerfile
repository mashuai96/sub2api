FROM ghcr.io/ranxi2001/sub2api@sha256:80a0502fd5f6ae034f6e70dd73ace224e197402c8075cd2b5ba00d2f2e47a132
ENV DATABASE_MIGRATION_MODE=validate
LABEL org.opencontainers.image.version="2.32.6-riyue-ms.96-r2"
LABEL org.opencontainers.image.revision="1b9d23ff457bc0e353a12b5ddc40e0e675a6e3f1"
LABEL org.opencontainers.image.source="https://github.com/mashuai96/sub2api"
LABEL io.riyue.sub-ms.upstream-revision="f66f699136666f1439f09d144f1a0226c072ef16"
LABEL io.riyue.sub-ms.source-manifest-sha256="aa5600fbafc259181062e6e253a7c0d1e5eb1fe3c13212be3c9c39374214625e"
LABEL io.riyue.sub-ms.ms94-coexistence="true"
LABEL subms96.release="1"
COPY --chown=1000:1000 sub2api /app/sub2api
COPY --chown=1000:1000 resources /app/resources
COPY THIRD_PARTY_NOTICES.md /app/THIRD_PARTY_NOTICES.md
COPY BEpusdt-GPL-3.0.txt /app/LICENSES/BEpusdt-GPL-3.0.txt
COPY --chmod=755 docker-entrypoint.sh /app/docker-entrypoint.sh
ENTRYPOINT ["/app/docker-entrypoint.sh"]
CMD ["/app/sub2api"]
