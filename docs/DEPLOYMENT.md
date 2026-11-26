# ProLead Meet — Production Deployment Checklist

1. **Environment Secrets (`.env`)**
   - Copy `.env.example` to `.env` and set `PROLEAD_ENV=production`.
   - Set strong, unique secrets for `TOKEN_SECRET`, `WEBHOOK_SECRET`, and `TURN_SECRET` (the backend refuses to start in production with empty defaults).
   - Set `PROLEAD_ALLOWED_ORIGIN` to your explicit frontend origin(s), e.g. `https://meet.example.com`.

2. **Database (`DB_DRIVER`)**
   - For multi-instance or high-concurrency deployments, set `DB_DRIVER=postgres` and `DATABASE_URL=postgres://user:pass@host:5432/prolead_meet?sslmode=require`.

3. **NAT Traversal & Media Ports**
   - Set `PUBLIC_IP` and `TURN_HOST` to your server's public IP or domain.
   - Open UDP ports `50000-50100` (Pion SFU), `3478` UDP/TCP, `5349` UDP/TCP, and `49152-65535/udp` (Coturn).

4. **TLS / HTTPS**
   - Mount `fullchain.pem` and `privkey.pem` into `/etc/nginx/certs/` in `deploy/docker-compose.yml`, expose port `443:443`, and uncomment the HTTPS server block and HTTP→HTTPS redirect in `deploy/nginx.conf`.
