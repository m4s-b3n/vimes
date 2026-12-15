ARG POSTGRES_IMAGE=postgres:17-alpine@sha256:69bacad2d537e24ac7f3e54cf875c3f0c2e8a985a40db3f63d27ab777748cd67
FROM ${POSTGRES_IMAGE} AS trust
FROM scratch
COPY --from=trust /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --chmod=0555 vimes /vimes
USER 65532:65532
ENTRYPOINT ["/vimes"]
