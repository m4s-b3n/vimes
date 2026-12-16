#!/usr/bin/env bash
set -euo pipefail

usage() {
  printf '%s\n' 'Usage: bash examples/k3d/up.sh --org ORG --app-id ID --key-file FILE --kubeconfig FILE' \
    '         [--read-branch-metadata] [--conditional-requests]' \
    '         [--interval 30m]' \
    '         [--collector-mode cronjob|serve]' \
    '         [--otlp-endpoint URL] [--otlp-headers-file FILE]' \
    '         [--alert-webhook-url-file FILE] [--upgrade]' \
    '  --upgrade  rebuild the image and upgrade the release in an existing cluster created by this script'
}

org='' app_id='' key_file='' kubeconfig='' webhook_file='' otlp_endpoint='' otlp_headers_file=''
read_branch_metadata=false conditional_requests=false upgrade=false collector_mode=cronjob interval=30m
while (($#)); do
  case "$1" in
    --help | -h)
      usage
      exit 0
      ;;
    --read-branch-metadata)
      read_branch_metadata=true
      shift
      ;;
    --conditional-requests)
      conditional_requests=true
      shift
      ;;
    --interval)
      if (($# < 2)) || [[ ! "$2" =~ ^[1-9][0-9]*(s|m|h)$ ]]; then
        printf 'Expected a Go duration such as 30m for --interval\n' >&2
        exit 2
      fi
      interval=$2
      shift 2
      ;;
    --collector-mode)
      if (($# < 2)) || [[ "$2" != cronjob && "$2" != serve ]]; then
        printf 'Expected cronjob or serve for --collector-mode\n' >&2
        exit 2
      fi
      collector_mode=$2
      shift 2
      ;;
    --otlp-endpoint | --otlp-headers-file)
      if (($# < 2)) || [[ -z "$2" || "$2" == --* ]]; then
        printf 'Missing value for %s\n' "$1" >&2
        exit 2
      fi
      case "$1" in
        --otlp-endpoint) otlp_endpoint=$2 ;;
        --otlp-headers-file) otlp_headers_file=$2 ;;
      esac
      shift 2
      ;;
    --upgrade)
      upgrade=true
      shift
      ;;
    --org | --app-id | --key-file | --kubeconfig | --alert-webhook-url-file)
      if (($# < 2)) || [[ -z "$2" || "$2" == --* ]]; then
        printf 'Missing value for %s\n' "$1" >&2
        exit 2
      fi
      case "$1" in
        --org) org=$2 ;;
        --app-id) app_id=$2 ;;
        --key-file) key_file=$2 ;;
        --kubeconfig) kubeconfig=$2 ;;
        --alert-webhook-url-file) webhook_file=$2 ;;
      esac
      shift 2
      ;;
    *)
      usage >&2
      exit 2
      ;;
  esac
done

if [[ ! "$org" =~ ^[A-Za-z0-9][A-Za-z0-9-]*$ || ! "$app_id" =~ ^[1-9][0-9]*$ ||
  ! -f "$key_file" || ! -r "$key_file" || -z "$kubeconfig" ]]; then
  usage >&2
  exit 2
fi
if [[ -n "$webhook_file" && ! -r "$webhook_file" ]]; then
  printf 'Cannot read the webhook URL file: %s\n' "$webhook_file" >&2
  exit 2
fi
if [[ -n "$otlp_headers_file" && ! -r "$otlp_headers_file" ]]; then
  printf 'Cannot read the OTLP headers file: %s\n' "$otlp_headers_file" >&2
  exit 2
fi
if [[ "$conditional_requests" == true && "$collector_mode" != serve ]]; then
  printf '%s\n' '--conditional-requests requires --collector-mode serve to reuse the installation token.' >&2
  exit 2
fi
if [[ -n "$otlp_endpoint" && "$collector_mode" != serve ]]; then
  printf '%s\n' '--otlp-endpoint requires --collector-mode serve.' >&2
  exit 2
fi
if [[ -n "$otlp_headers_file" && -z "$otlp_endpoint" ]]; then
  printf '%s\n' '--otlp-headers-file requires --otlp-endpoint.' >&2
  exit 2
fi
if [[ "$upgrade" == false && (-e "$kubeconfig" || -L "$kubeconfig") ]]; then
  printf 'Refusing to overwrite the kubeconfig: %s\n' "$kubeconfig" >&2
  exit 2
fi
if [[ "$upgrade" == true && ! -f "$kubeconfig" ]]; then
  printf 'No kubeconfig to upgrade: %s\n' "$kubeconfig" >&2
  exit 2
fi
for tool in docker go helm jq k3d kubectl openssl; do
  if ! command -v "$tool" >/dev/null; then
    printf 'Missing required command: %s\n' "$tool" >&2
    exit 2
  fi
done
openssl rsa -in "$key_file" -passin pass: -noout

example=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
repo=$(cd -- "$example/../.." && pwd)
cluster=vimes-local
namespace=vimes
umask 077
tmp=$(mktemp -d)
trap 'rm -f -- "$tmp/"{ca.crt,ca.key,ca.srl,tls.crt,tls.csr,tls.ext,tls.key,admin,reader,login,db-url,openssl.log,image-id} "$tmp/build/"{Dockerfile,dist/vimes}; rmdir -- "$tmp/build/dist" "$tmp/build" "$tmp"' EXIT
mkdir -p -- "$tmp/build/dist"

chart_args=(
  --set-string "organization=$org"
  --set "appID=$app_id"
  --set "readBranchMetadata=$read_branch_metadata"
  --set "conditionalRequests=$conditional_requests"
  --set-string "interval=$interval"
  --set-string "collectorMode=$collector_mode"
  --set persistPostgres=true
  --set-file "dashboard.provider=$repo/deploy/grafana/provisioning/dashboards/vimes.yaml"
  --set-file "dashboard.datasource=$repo/deploy/grafana/provisioning/datasources/vimes.yaml"
  --set-file "dashboard.alerting=$repo/deploy/grafana/provisioning/alerting/vimes.yaml"
  --set-file "dashboard.webhook=$repo/deploy/grafana/provisioning/alerting/webhook.yaml"
  --set-file "reportingSQL=$repo/deploy/postgres/reporting-role.sql"
  --set-file "dashboard.overview=$repo/deploy/grafana/dashboards/overview.json"
  --set-file "dashboard.inventory=$repo/deploy/grafana/dashboards/inventory.json"
  --set-file "dashboard.compliance=$repo/deploy/grafana/dashboards/compliance.json"
  --set-file "dashboard.actions=$repo/deploy/grafana/dashboards/actions.json"
  --set-file "dashboard.health=$repo/deploy/grafana/dashboards/health.json"
)
if [[ -n "$otlp_endpoint" ]]; then
  chart_args+=(--set-string "telemetry.otlpEndpoint=$otlp_endpoint")
fi
if [[ -n "$otlp_headers_file" ]]; then
  chart_args+=(--set-string "telemetry.headersSecret=otlp-headers")
fi
if [[ -n "$webhook_file" ]]; then
  chart_args+=(--set alertWebhookSecret=alert-webhook)
fi
helm lint "$example/chart" "${chart_args[@]}"
postgres_image=$(helm template vimes "$example/chart" "${chart_args[@]}" \
  --show-only templates/postgres.yaml | awk '$1 == "image:" {gsub(/"/, "", $2); print $2}')
arch=$(docker version --format '{{.Server.Arch}}')
(
  cd -- "$repo"
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$tmp/build/dist/vimes" ./cmd/vimes
)
# Keep the build context limited to the binary; never send local credentials to Docker.
cp -- "$example/Dockerfile" "$tmp/build/Dockerfile"
docker build --build-arg "POSTGRES_IMAGE=$postgres_image" --iidfile "$tmp/image-id" "$tmp/build"
image_id=$(<"$tmp/image-id")
image="vimes-local:${image_id#sha256:}"
docker tag "$image_id" "$image"
chart_args+=(--set-string "images.vimes=$image")

k=(kubectl --kubeconfig "$kubeconfig" --namespace "$namespace")
apply_webhook_secret() {
  if [[ -n "$webhook_file" ]]; then
    "${k[@]}" create secret generic alert-webhook --from-file="url=$webhook_file" \
      --dry-run=client -o yaml | "${k[@]}" apply -f - >/dev/null
  fi
}
apply_otlp_secret() {
  if [[ -n "$otlp_headers_file" ]]; then
    "${k[@]}" create secret generic otlp-headers --from-file="headers=$otlp_headers_file" \
      --dry-run=client -o yaml | "${k[@]}" apply -f - >/dev/null
  fi
}
if [[ "$upgrade" == true ]]; then
  k3d image import "$image" --cluster "$cluster"
  apply_webhook_secret
  apply_otlp_secret
  helm upgrade vimes "$example/chart" --kubeconfig "$kubeconfig" --namespace "$namespace" "${chart_args[@]}"
  revision=$(helm status vimes --kubeconfig "$kubeconfig" --namespace "$namespace" -o json | jq -r .version)
  if [[ "$collector_mode" == serve ]]; then
    "${k[@]}" rollout status deployment/collector --timeout=250s
  else
    "${k[@]}" wait --for=condition=complete "job/collect-initial-$revision" --timeout=250s
  fi
  "${k[@]}" rollout status deployment/grafana --timeout=120s
  exit 0
fi

openssl req -x509 -newkey rsa:2048 -nodes -days 7 -sha256 \
  -subj '/CN=Vimes local PostgreSQL CA' -addext 'basicConstraints=critical,CA:TRUE' \
  -keyout "$tmp/ca.key" -out "$tmp/ca.crt" 2>"$tmp/openssl.log" || {
  cat "$tmp/openssl.log" >&2
  exit 1
}
openssl req -new -newkey rsa:2048 -nodes -subj '/CN=postgres' \
  -keyout "$tmp/tls.key" -out "$tmp/tls.csr" 2>"$tmp/openssl.log" || {
  cat "$tmp/openssl.log" >&2
  exit 1
}
printf 'subjectAltName=DNS:postgres\nextendedKeyUsage=serverAuth\n' >"$tmp/tls.ext"
openssl x509 -req -in "$tmp/tls.csr" -CA "$tmp/ca.crt" -CAkey "$tmp/ca.key" \
  -CAcreateserial -days 7 -sha256 -extfile "$tmp/tls.ext" -out "$tmp/tls.crt"

admin=$(openssl rand -hex 24)
printf '%s' "$admin" >"$tmp/admin"
reader=$(openssl rand -hex 24)
login=$(openssl rand -hex 24)
printf '%s' "$reader" >"$tmp/reader"
printf '%s' "$login" >"$tmp/login"
printf 'postgres://postgres:%s@postgres:5432/vimes?sslmode=verify-full&sslrootcert=/ca/ca.crt' \
  "$admin" >"$tmp/db-url"
unset admin reader login

mkdir -p -- "$(dirname -- "$kubeconfig")"
k3d cluster create --config "$example/k3d.yaml"
(
  set -o noclobber
  k3d kubeconfig get "$cluster" >"$kubeconfig"
)
k3d image import "$image" --cluster "$cluster"
"${k[@]}" create namespace "$namespace"
"${k[@]}" create secret generic github-app \
  --from-file="key.pem=$key_file"
"${k[@]}" create secret generic postgres-admin --from-file="password=$tmp/admin"
"${k[@]}" create secret tls postgres-tls --cert="$tmp/tls.crt" --key="$tmp/tls.key"
"${k[@]}" create configmap postgres-ca --from-file="ca.crt=$tmp/ca.crt"
"${k[@]}" create secret generic inventory-database --from-file="url=$tmp/db-url"
"${k[@]}" create secret generic grafana-reporting --from-file="password=$tmp/reader"
"${k[@]}" create secret generic grafana-login --from-file="password=$tmp/login"

apply_webhook_secret
apply_otlp_secret
helm install vimes "$example/chart" --kubeconfig "$kubeconfig" --namespace "$namespace" "${chart_args[@]}"
if [[ "$collector_mode" == serve ]]; then
  "${k[@]}" rollout status deployment/collector --timeout=250s
else
  if ! "${k[@]}" wait --for=condition=complete job/collect-initial-1 --timeout=250s; then
    "${k[@]}" get pods
    printf '%s\n' 'Collection did not complete. Inspect the Job and its container logs locally.' >&2
    exit 1
  fi
fi
"${k[@]}" rollout status deployment/grafana --timeout=120s

printf '\nGet the generated password for Grafana user admin:\n'
printf '  kubectl --kubeconfig %q -n vimes get secret grafana-login -o jsonpath=%q | base64 -d; echo\n' \
  "$kubeconfig" '{.data.password}'
printf 'Port-forward Grafana:\n'
printf '  kubectl --kubeconfig %q -n vimes port-forward svc/grafana 3000:3000\n' "$kubeconfig"
printf 'Open http://localhost:3000 (the Vimes overview is the home dashboard)\n'
