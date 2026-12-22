FROM golang:1.26.11-alpine3.24@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab AS go-toolchain

FROM python:3.12-alpine3.24@sha256:c5ba3deef00c7758561a0f03c26f44f10589263d40e732b8748e0d1f38f6dd89

COPY --from=go-toolchain /usr/local/go /usr/local/go

ENV \
    GOROOT=/usr/local/go \
    PATH="/usr/local/go/bin:${PATH}" \
    GOWORK=off \
    GOENV=off \
    GOTOOLCHAIN=local \
    GOFLAGS= \
    PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUTF8=1 \
    GOCACHE=/tmp/go-build \
    GOMODCACHE=/tmp/go-modcache

RUN --mount=type=secret,id=host-ca,target=/run/secrets/host-ca.pem,required=false \
    --mount=type=bind,source=alpine-apk-index.lock.json,target=/run/alpine-apk-index.lock.json,readonly \
    --mount=type=bind,source=install_apk_dependencies.py,target=/run/install_apk_dependencies.py,readonly \
    --mount=type=bind,source=run_suite.py,target=/run/run_suite.py,readonly \
    --mount=type=bind,source=duration_profile.py,target=/run/duration_profile.py,readonly \
    --mount=type=bind,source=artifact_identity.py,target=/run/artifact_identity.py,readonly \
    set -eu; \
    if [ -f /run/secrets/host-ca.pem ]; then \
      install -m 0644 /run/secrets/host-ca.pem /usr/local/share/ca-certificates/vibereal-build-host.crt; \
      update-ca-certificates; \
    fi; \
    python3 -B /run/install_apk_dependencies.py /run/alpine-apk-index.lock.json; \
    install -m 0755 /run/run_suite.py /usr/local/bin/vibereal-docker-ci; \
    install -m 0644 /run/duration_profile.py /usr/local/bin/duration_profile.py; \
    install -m 0644 /run/artifact_identity.py /usr/local/bin/artifact_identity.py; \
    if [ -f /run/secrets/host-ca.pem ]; then \
      rm -f /usr/local/share/ca-certificates/vibereal-build-host.crt; \
      update-ca-certificates --fresh; \
    fi

ENTRYPOINT ["python3", "-B", "/usr/local/bin/vibereal-docker-ci"]
