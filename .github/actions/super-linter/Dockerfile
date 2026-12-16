FROM ghcr.io/super-linter/super-linter:v9.0.0@sha256:7620fb6f07a1908b0642d9ddc4f49da7d9f2b9497bcafee4d3d151d1e5567c0b
ADD --checksum=sha256:9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758 \
    https://github.com/golangci/golangci-lint/releases/download/v2.16.0/golangci-lint-2.16.0-linux-amd64.tar.gz /tmp/golangci-lint.tar.gz
# Send packages rather than unrelated named files to the fast Go check.
RUN build=/action/lib/functions/buildFileList.sh; worker=/action/lib/functions/worker.sh; \
    tar -xzOf /tmp/golangci-lint.tar.gz golangci-lint-2.16.0-linux-amd64/golangci-lint > /usr/bin/golangci-lint \
    && rm /tmp/golangci-lint.tar.gz \
    && grep -Fq 'echo "${FILE}" >>"${FILE_ARRAYS_DIRECTORY_PATH}/file-array-GO"' "$build" \
    && grep -Fq '[[ "${FILE_TYPE}" == "GITLEAKS" ]] ||' "$worker" \
    && sed -i 's@echo "${FILE}" >>"${FILE_ARRAYS_DIRECTORY_PATH}/file-array-GO"@{ grep -Fxq "${FILE_DIR_NAME}" "${FILE_ARRAYS_DIRECTORY_PATH}/file-array-GO" 2>/dev/null || echo "${FILE_DIR_NAME}" >>"${FILE_ARRAYS_DIRECTORY_PATH}/file-array-GO"; }@' "$build" \
    && sed -i '/\[\[ "${FILE_TYPE}" == "GITLEAKS" \]\] ||/a\    [[ "${FILE_TYPE}" == "GO" ]] ||' "$worker" \
    && sed -i '/^LINTER_COMMANDS_ARRAY_GO=/s/golangci-lint run /golangci-lint run --allow-parallel-runners /' /action/lib/functions/linterCommands.sh
