#!/usr/bin/env bash
set -euo pipefail

usage() {
  printf '%s\n' 'Usage: bash examples/k3d/up.sh --org ORG --app-id ID --key-file FILE --kubeconfig FILE [--read-branch-metadata]'
}

org= app_id= key_file= kubeconfig= read_branch_metadata=false
while (($#)); do
  case "$1" in
    --help|-h) usage; exit 0 ;;
    --read-branch-metadata) read_branch_metadata=true; shift ;;
    --org|--app-id|--key-file|--kubeconfig)
      if (($# < 2)) || [[ -z "$2" || "$2" == --* ]]; then
        printf 'Missing value for %s\n' "$1" >&2
        exit 2
      fi
      case "$1" in
        --org) org=$2 ;;
        --app-id) app_id=$2 ;;
        --key-file) key_file=$2 ;;
        --kubeconfig) kubeconfig=$2 ;;
      esac
      shift 2 ;;
    *) usage >&2; exit 2 ;;
  esac
done

if [[ ! "$org" =~ ^[A-Za-z0-9][A-Za-z0-9-]*$ || ! "$app_id" =~ ^[1-9][0-9]*$ ||
      ! -f "$key_file" || ! -r "$key_file" || -z "$kubeconfig" ]]; then
  usage >&2
  exit 2
fi
if [[ -e "$kubeconfig" || -L "$kubeconfig" ]]; then
  printf 'Refusing to overwrite the kubeconfig: %s\n' "$kubeconfig" >&2
  exit 2
fi
for tool in docker go helm k3d kubectl openssl; do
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
trap 'rm -f -- "$tmp/"{ca.crt,ca.key,ca.srl,tls.crt,tls.csr,tls.ext,tls.key,app-id,admin,reader,login,db-url,openssl.log} "$tmp/build/"{Dockerfile,vimes}; rmdir -- "$tmp/build" "$tmp"' EXIT
mkdir -- "$tmp/build"

chart_args=(
  --set-string "organization=$org"
  --set "readBranchMetadata=$read_branch_metadata"
  --set persistPostgres=true
  --set-file "dashboard.provider=$repo/deploy/grafana/provisioning/dashboards/vimes.yaml"
  --set-file "dashboard.datasource=$repo/deploy/grafana/provisioning/datasources/vimes.yaml"
  --set-file "dashboard.alerting=$repo/deploy/grafana/provisioning/alerting/vimes.yaml"
  --set-file "dashboard.inventory=$repo/deploy/grafana/dashboards/inventory.json"
  --set-file "dashboard.compliance=$repo/deploy/grafana/dashboards/compliance.json"
  --set-file "dashboard.actions=$repo/deploy/grafana/dashboards/actions.json"
  --set-file "dashboard.health=$repo/deploy/grafana/dashboards/health.json"
)
helm lint "$example/chart" "${chart_args[@]}"
postgres_image=$(helm template vimes "$example/chart" "${chart_args[@]}" \
  --show-only templates/postgres.yaml | awk '$1 == "image:" {gsub(/"/, "", $2); print $2}')
arch=$(docker version --format '{{.Server.Arch}}')
(
  cd -- "$repo"
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$tmp/build/vimes" ./cmd/vimes
)
# Keep the build context limited to the binary; never send local credentials to Docker.
cp -- "$example/Dockerfile" "$tmp/build/Dockerfile"
docker build --build-arg "POSTGRES_IMAGE=$postgres_image" --tag vimes-local:dev "$tmp/build"

openssl req -x509 -newkey rsa:2048 -nodes -days 7 -sha256 \
  -subj '/CN=Vimes local PostgreSQL CA' -addext 'basicConstraints=critical,CA:TRUE' \
  -keyout "$tmp/ca.key" -out "$tmp/ca.crt" 2>"$tmp/openssl.log" || { cat "$tmp/openssl.log" >&2; exit 1; }
openssl req -new -newkey rsa:2048 -nodes -subj '/CN=postgres' \
  -keyout "$tmp/tls.key" -out "$tmp/tls.csr" 2>"$tmp/openssl.log" || { cat "$tmp/openssl.log" >&2; exit 1; }
printf 'subjectAltName=DNS:postgres\nextendedKeyUsage=serverAuth\n' > "$tmp/tls.ext"
openssl x509 -req -in "$tmp/tls.csr" -CA "$tmp/ca.crt" -CAkey "$tmp/ca.key" \
  -CAcreateserial -days 7 -sha256 -extfile "$tmp/tls.ext" -out "$tmp/tls.crt"

printf '%s' "$app_id" > "$tmp/app-id"
admin=$(openssl rand -hex 24)
printf '%s' "$admin" > "$tmp/admin"
reader=$(openssl rand -hex 24)
login=$(openssl rand -hex 24)
printf '%s' "$reader" > "$tmp/reader"
printf '%s' "$login" > "$tmp/login"
printf 'postgres://postgres:%s@postgres:5432/vimes?sslmode=verify-full&sslrootcert=/ca/ca.crt' \
  "$admin" > "$tmp/db-url"
unset admin reader login

mkdir -p -- "$(dirname -- "$kubeconfig")"
k3d cluster create --config "$example/k3d.yaml"
(set -o noclobber; k3d kubeconfig get "$cluster" > "$kubeconfig")
k=(kubectl --kubeconfig "$kubeconfig" --namespace "$namespace")
k3d image import vimes-local:dev --cluster "$cluster"
"${k[@]}" create namespace "$namespace"
"${k[@]}" create secret generic github-app \
  --from-file="id=$tmp/app-id" --from-file="key.pem=$key_file"
"${k[@]}" create secret generic postgres-admin --from-file="password=$tmp/admin"
"${k[@]}" create secret tls postgres-tls --cert="$tmp/tls.crt" --key="$tmp/tls.key"
"${k[@]}" create configmap postgres-ca --from-file="ca.crt=$tmp/ca.crt"
"${k[@]}" create secret generic inventory-database --from-file="url=$tmp/db-url"
"${k[@]}" create secret generic grafana-reporting --from-file="password=$tmp/reader"
"${k[@]}" create secret generic grafana-login --from-file="password=$tmp/login"

helm install vimes "$example/chart" --kubeconfig "$kubeconfig" --namespace "$namespace" "${chart_args[@]}"
if ! "${k[@]}" wait --for=condition=complete job/collect-initial-1 --timeout=250s; then
  "${k[@]}" get pods
  printf '%s\n' 'Collection did not complete. Inspect the Job and its container logs locally.' >&2
  exit 1
fi
"${k[@]}" rollout status deployment/grafana --timeout=120s

printf '\nGet the generated password for Grafana user admin:\n'
printf '  kubectl --kubeconfig %q -n vimes get secret grafana-login -o jsonpath=%q | base64 -d; echo\n' \
  "$kubeconfig" '{.data.password}'
printf 'Port-forward Grafana:\n'
printf '  kubectl --kubeconfig %q -n vimes port-forward svc/grafana 3000:3000\n' "$kubeconfig"
printf 'Open http://localhost:3000/d/vimes-compliance\n'
