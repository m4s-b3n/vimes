ARG POSTGRES_IMAGE=postgres:17-alpine
FROM ${POSTGRES_IMAGE} AS trust
FROM scratch
COPY --from=trust /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --chmod=0555 vimes /vimes
USER 65532:65532
ENTRYPOINT ["/vimes"]
