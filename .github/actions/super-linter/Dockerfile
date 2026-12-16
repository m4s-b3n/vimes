FROM golangci/golangci-lint:v2.16.0@sha256:8e228091f8898f4c47250baee41ec2a45efe3a4e8d34872a3d041b05ce86ff93 AS go-linter
FROM ghcr.io/super-linter/super-linter:v9.0.0@sha256:7620fb6f07a1908b0642d9ddc4f49da7d9f2b9497bcafee4d3d151d1e5567c0b
COPY --from=go-linter /usr/bin/golangci-lint /usr/bin/golangci-lint
# Send packages rather than unrelated named files to the fast Go check.
RUN build=/action/lib/functions/buildFileList.sh; worker=/action/lib/functions/worker.sh; \
    grep -Fq 'echo "${FILE}" >>"${FILE_ARRAYS_DIRECTORY_PATH}/file-array-GO"' "$build" \
    && grep -Fq '[[ "${FILE_TYPE}" == "GITLEAKS" ]] ||' "$worker" \
    && sed -i 's@echo "${FILE}" >>"${FILE_ARRAYS_DIRECTORY_PATH}/file-array-GO"@{ grep -Fxq "${FILE_DIR_NAME}" "${FILE_ARRAYS_DIRECTORY_PATH}/file-array-GO" 2>/dev/null || echo "${FILE_DIR_NAME}" >>"${FILE_ARRAYS_DIRECTORY_PATH}/file-array-GO"; }@' "$build" \
    && sed -i '/\[\[ "${FILE_TYPE}" == "GITLEAKS" \]\] ||/a\    [[ "${FILE_TYPE}" == "GO" ]] ||' "$worker" \
    && sed -i '/^LINTER_COMMANDS_ARRAY_GO=/s/golangci-lint run /golangci-lint run --allow-parallel-runners /' /action/lib/functions/linterCommands.sh
