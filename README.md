# Fort Secret API

Use this small Go API to test which environment variables reach a container after `fort up`. It reads the configuration once at startup. It needs no database, writable volume or external Go modules.

| Request | Result |
| --- | --- |
| `GET /healthz` | Public. Returns `200` and `{"status":"ok"}`. |
| `GET /api/env-variables` | Returns the public example values as JSON. A missing or incorrect bearer token returns `401`. |

Use disposable values only. The example uses plain HTTP on host loopback. The API returns only the public names shown below, not the full process environment. `API_TOKEN_SOURCE` identifies the source of the token without revealing the token. Do not put credentials in the public fields.

## Test a release with Fort

1. On your workstation, copy `.env.example` to `.env`. Run [Fort](https://github.com/SppamLite/fort-hamilton) in that directory and import `.env` as `secret-api-production`.
2. Keep only `APP_ENV` and `API_TOKEN` in Fort. Set `APP_ENV` to `production`. Replace the local token with a fresh disposable token, for example the output of `openssl rand -hex 24`. Save the private key outside the repository and keep the key file on the workstation.
3. Download `compose.yaml` from the [release assets](https://github.com/SppamLite/fort-secret-api/releases). The source template contains a placeholder. Each release replaces it with the published image digest. If no release exists yet, use the local build below.
4. On a Linux amd64 server with Fort, rootless Podman and compatible `podman-compose`, put only `compose.yaml` and `secret-api-production.fort.json` in an empty project directory.
5. In that directory, compare the image reference with the release notes. As the deployment user, pull the pinned image and launch the service:

```sh
image=$(awk '$1 == "image:" {print $2}' compose.yaml)
podman pull "$image"
fort up
```

Review the image and secret destinations. Confirm the plan and paste the private key at the masked prompt. In Cockpit, open the container logs. Look for `APP_ENV=production`, `API_TOKEN=configured source=/run/secrets/api-token` and `listening on 0.0.0.0:8080`.

In Bash on the server, run the following commands. Expect `200`, `401` and then the JSON object below.

```bash
base=http://127.0.0.1:8080
curl -i "$base/healthz"
curl -i "$base/api/env-variables"
read -rs -p 'Disposable API token: ' token; echo
curl -fsS -H "Authorization: Bearer $token" "$base/api/env-variables"
unset token
```

```json
{
  "APP_ENV": "production",
  "API_TOKEN_SOURCE": "/run/secrets/api-token",
  "LOG_LEVEL": "info",
  "HTTP_HOST": "0.0.0.0",
  "HTTP_PORT": "8080",
  "HTTP_READ_TIMEOUT": "5s",
  "HTTP_WRITE_TIMEOUT": "10s",
  "HTTP_MAX_BODY_BYTES": "65536",
  "CORS_ALLOWED_ORIGIN": "https://app.example.test",
  "SQLITE_PATH": "/data/messages.db",
  "SQLITE_BUSY_TIMEOUT_MS": "5000",
  "SQLITE_JOURNAL_MODE": "WAL"
}
```

Fort supplies `APP_ENV` as an environment variable and `API_TOKEN` as a mounted file. Compose supplies the other values. `SQLITE_*` and `HTTP_MAX_BODY_BYTES` are optional sample values. The API reports them as strings if present. It never opens a database or accepts message uploads.

To test an update, change `APP_ENV` to `staging` and replace the token on the workstation. Transfer the updated encrypted document and run `fort up` again. The old token must return `401`. The replacement token must return `"APP_ENV":"staging"`.

To test token delivery through the environment instead, replace the second entry under `services.api.secrets` with this mapping and run `fort up` again:

```yaml
      - source: api-token
        type: env
        target: API_TOKEN
```

Expect `"API_TOKEN_SOURCE":"environment"`. Use only one token source. The API rejects conflicting sources, unreadable files and empty tokens.

## Run locally

Run `make` to list the commands. For a quick test, run `make smoke`. It builds the image, tests both endpoints on a temporary loopback port and removes the container. It needs Podman, curl and jq. For Docker, use `make smoke ENGINE=docker`.

| Command | Purpose |
| --- | --- |
| `make test` | Run Go tests and `go vet` with the Go version in `go.mod` or newer. |
| `make image` | Build `localhost/fort-secret-api:test` without starting it. |
| `make container` | Build and run with `.env.example`. Use `make container PORT=8081` if port 8080 is busy. |
| `make run` | Run from source with `.env` if present, otherwise `.env.example`. |

Before you use `make run`, review the environment file because the shell runs its contents as commands. To customize the example, copy `.env.example` to `.env` if `.env` does not already exist.

In another terminal, use the example token. Expect `development` and `environment` for `APP_ENV` and `API_TOKEN_SOURCE`.

```sh
curl -fsS -H 'Authorization: Bearer local-demo-only' http://127.0.0.1:8080/api/env-variables
```

## Release

Run `make test` and `make smoke` before you push. The [GitHub Actions workflow](.github/workflows/release.yml) repeats these commands on every branch push and version tag.

| Push | Result after tests pass |
| --- | --- |
| Any non-default branch | Build and test only. |
| Default branch | Publish `ghcr.io/sppamlite/fort-secret-api:latest` for quick tests. |
| Version tag such as `v0.1.0` | Publish the versioned image and a GitHub release with a digest-pinned `compose.yaml` and image and binary sizes. |

After the first default-branch push, make the GHCR package public. For a release, tag the tested commit with `git tag v0.1.0` and push the tag with `git push origin v0.1.0`. Choose a new version for each release. A fresh runner must pull the image without credentials before the release appears. Use the release asset for repeatable Fort tests because `latest` changes with each default-branch push.

The Fort acceptance test must use `/api/env-variables` and `APP_ENV` instead of the old `/api/message` greeting. Keep prior tested digests available for older tests.
