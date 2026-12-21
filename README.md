# Chat Wrapped

Run: `go run .` then open http://localhost:8080. Test: `go test ./...`

## Vercel
Push to GitHub and import the repo (or run `vercel`). `vercel.json` selects the Go preset.

## OCI
1. Build on your computer: `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o chatwrapped .` (use `arm64` on an Ampere server).
2. Copy the binary to `/opt/chatwrapped/` and `deploy/chatwrapped.service` to `/etc/systemd/system/`.
3. `sudo systemctl enable --now chatwrapped`
4. Install Caddy, put your domain in `deploy/Caddyfile`, copy it to `/etc/caddy/Caddyfile`, then `sudo systemctl reload caddy`.
5. Open ports 80 and 443 in the OCI security list and the server firewall. Add 1–2 GB of swap.
