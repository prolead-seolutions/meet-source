# ProLead Meet — Bare-Metal Production Deployment Guide

This guide covers deploying **ProLead Meet** directly on a Linux server (Ubuntu/Debian) using `systemd`, `nginx`, `postgresql`, and `coturn` — **without Docker**.

---

## 1. Build the Production Bundle
From the repository root:
```bash
chmod +x deploy/bare-metal/build.sh
./deploy/bare-metal/build.sh ./dist-prod
```
This produces `./dist-prod/` containing:
- `backend/server` (static Go binary)
- `frontend/` (compiled Angular SPA static assets)
- `prolead-meet.service`, `nginx-prolead.conf`, `turnserver.conf`, `prolead.env.example`

---

## 2. Install Server Dependencies
```bash
sudo apt update
sudo apt install -y nginx postgresql coturn certbot python3-certbot-nginx
```

---

## 3. Configure PostgreSQL
```bash
sudo -u postgres psql -c "CREATE USER prolead WITH PASSWORD 'STRONG_DB_PASSWORD';"
sudo -u postgres psql -c "CREATE DATABASE prolead_meet OWNER prolead;"
```

---

## 4. Install Backend Binary & Environment
```bash
sudo useradd --system --no-create-home --shell /usr/sbin/nologin prolead || true
sudo mkdir -p /opt/prolead-meet/data /etc/prolead-meet
sudo cp dist-prod/backend/server /opt/prolead-meet/server
sudo chmod +x /opt/prolead-meet/server
sudo chown -R prolead:prolead /opt/prolead-meet

sudo cp dist-prod/prolead.env.example /etc/prolead-meet/prolead.env
sudo chmod 600 /etc/prolead-meet/prolead.env
```
Edit `/etc/prolead-meet/prolead.env` and set:
- `PROLEAD_ENV=production`
- `PORT=9095`
- `PROLEAD_ALLOWED_ORIGIN=https://meet.example.com`
- `DB_DRIVER=postgres`
- `DATABASE_URL=postgres://prolead:STRONG_DB_PASSWORD@127.0.0.1:5432/prolead_meet?sslmode=disable`
- Strong random values for `AUTH_SECRET`, `TOKEN_SECRET`, `WEBHOOK_SECRET`, and `TURN_SECRET`
- `PUBLIC_IP=<SERVER_PUBLIC_IP>` and `TURN_HOST=meet.example.com`

Start the backend service:
```bash
sudo cp dist-prod/prolead-meet.service /etc/systemd/system/prolead-meet.service
sudo systemctl daemon-reload
sudo systemctl enable --now prolead-meet
sudo systemctl status prolead-meet
```

---

## 5. Configure Coturn (STUN/TURN)
Edit `/etc/turnserver.conf` using `dist-prod/turnserver.conf`, setting:
- `realm=meet.example.com` and `server-name=meet.example.com`
- `static-auth-secret=<SAME_VALUE_AS_TURN_SECRET>`
Then enable and start:
```bash
sudo systemctl enable --now coturn
```

---

## 6. Configure Nginx & TLS (Certbot)
```bash
sudo mkdir -p /var/www/prolead-meet
sudo cp -r dist-prod/frontend/* /var/www/prolead-meet/
sudo cp dist-prod/nginx-prolead.conf /etc/nginx/sites-available/prolead-meet
# Update server_name in /etc/nginx/sites-available/prolead-meet
sudo ln -sf /etc/nginx/sites-available/prolead-meet /etc/nginx/sites-enabled/prolead-meet
sudo nginx -t && sudo systemctl reload nginx

# Issue Let's Encrypt TLS certificate (required for camera/mic access)
sudo certbot --nginx -d meet.example.com
```

---

## 7. Firewall Ports
```bash
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw allow 3478/tcp
sudo ufw allow 3478/udp
sudo ufw allow 5349/tcp
sudo ufw allow 5349/udp
sudo ufw allow 50000:50100/udp   # Pion SFU media
sudo ufw allow 49152:65535/udp   # Coturn media relay
```
