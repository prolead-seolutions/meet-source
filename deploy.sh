#!/bin/bash
# ==============================================================================
# ProLead Meet - Production Conferencing & SFU Engine Deployment Script
# Direct On-Server Go Compilation & Angular SPA Build & Nginx Web Hosting
# Subdomain: meet.proleadsolutions.co
# Usage: sudo bash deploy.sh
# ==============================================================================

set -e

# Trap errors and print line number
trap 'echo -e "\033[0;31m[ERROR] deploy.sh failed at line $LINENO — exit code $?\033[0m" >&2' ERR

# Configuration
APP_NAME="prolead-meet"
APP_DIR="/opt/prolead-meet/backend"
WEB_DIR="/var/www/prolead-meet"
USER="afari"
GROUP="www-data"
BACKEND_PORT=9095
DEFAULT_DOMAIN="meet.proleadsolutions.co"
PROLEAD_ALLOWED_ORIGIN="https://meet.proleadsolutions.co,https://getpromentor.com,https://www.getpromentor.com,https://admin.getpromentor.com"

# Cloudflare Cache Purge (optional)
CF_ZONE_ID=""
CF_API_TOKEN=""

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
BOLD='\033[1m'
NC='\033[0m' # No Color

# Check if running as root
if [ "$EUID" -ne 0 ]; then 
    echo -e "${RED}Please run as root (use: sudo bash deploy.sh)${NC}"
    exit 1
fi

echo -e "${BLUE}================================================================${NC}"
echo -e "${CYAN}${BOLD}       PROLEAD MEET - PRODUCTION SYSTEM DEPLOYMENT             ${NC}"
echo -e "${CYAN}             Subdomain: https://$DEFAULT_DOMAIN                ${NC}"
echo -e "${BLUE}================================================================${NC}"
echo ""

echo -e "${YELLOW}Phase 1: System Dependencies & Toolchain Verification${NC}"

# Detect running user
if ! id "$USER" &>/dev/null; then
    if [ -n "$SUDO_USER" ]; then
        USER="$SUDO_USER"
    else
        USER="prolead"
        echo -e "${YELLOW}Creating service user $USER...${NC}"
        useradd -m -s /bin/bash "$USER" || true
    fi
fi

# Ensure Go toolchain
if ! command -v go &> /dev/null && [ ! -f "/usr/local/go/bin/go" ]; then
    echo -e "${YELLOW}Go is not installed. Installing Go 1.26...${NC}"
    wget -q https://go.dev/dl/go1.26.0.linux-amd64.tar.gz || wget -q https://go.dev/dl/go1.25.0.linux-amd64.tar.gz
    rm -rf /usr/local/go
    tar -C /usr/local -xzf go*.linux-amd64.tar.gz
    rm -f go*.linux-amd64.tar.gz
    export PATH=$PATH:/usr/local/go/bin
    echo "export PATH=\$PATH:/usr/local/go/bin" >> /etc/profile
    echo -e "${GREEN}✓ Go installed successfully.${NC}"
else
    export PATH=$PATH:/usr/local/go/bin
    echo -e "${GREEN}✓ Go toolchain detected: $(go version)${NC}"
fi

# Ensure Node.js & npm
if ! command -v node &> /dev/null; then
    echo -e "${YELLOW}Node.js is not installed. Installing Node.js 22 LTS...${NC}"
    curl -fsSL https://deb.nodesource.com/setup_22.x | bash -
    apt-get install -y -qq nodejs
    echo -e "${GREEN}✓ Node.js installed successfully.${NC}"
fi

export PATH=$PATH:/usr/bin:/usr/local/bin:/snap/bin
SUDO_USER_HOME=$(getent passwd "${SUDO_USER:-$USER}" | cut -d: -f6)
for NVM_DIR in "$SUDO_USER_HOME/.nvm" "/root/.nvm"; do
    if [ -d "$NVM_DIR" ]; then
        NVM_NODE=$(ls "$NVM_DIR/versions/node" 2>/dev/null | sort -V | tail -1)
        [ -n "$NVM_NODE" ] && export PATH="$NVM_DIR/versions/node/$NVM_NODE/bin:$PATH"
        break
    fi
done

echo -e "${GREEN}✓ Node $(node -v) / npm $(npm -v) active${NC}"

# Ensure required packages
apt-get update -qq
apt-get install -y -qq git curl make nginx ufw rsync sqlite3 coturn

echo -e "${YELLOW}Phase 1.5: Kernel Socket Buffers & WebRTC Limits Hardening${NC}"
mkdir -p /etc/sysctl.d /etc/systemd/journald.conf.d

cat << 'SYSCTL_EOF' > /etc/sysctl.d/99-promentor.conf
# High-concurrency socket buffers & connection backlogs for WebRTC media
net.core.rmem_max = 16777216
net.core.wmem_max = 16777216
net.core.rmem_default = 262144
net.core.wmem_default = 262144
fs.file-max = 2097152
net.core.somaxconn = 65535
net.ipv4.tcp_max_syn_backlog = 8192
net.ipv4.ip_local_port_range = 1024 65535
SYSCTL_EOF

sysctl --system >/dev/null 2>&1 || true
echo -e "${GREEN}✓ Kernel socket buffers & file descriptors tuned (99-promentor.conf)${NC}"

# Cap systemd journald log disk usage to 1GB
cat << 'JOURNAL_EOF' > /etc/systemd/journald.conf.d/promentor.conf
[Journal]
SystemMaxUse=1G
SystemMaxFileSize=100M
JOURNAL_EOF

systemctl restart systemd-journald >/dev/null 2>&1 || true
echo -e "${GREEN}✓ Systemd journal size capped at 1GB${NC}"

# Configure Fail2ban for SSH and Nginx Rate Limits
if command -v fail2ban-client &>/dev/null || [ -d /etc/fail2ban ]; then
    cat << 'FAIL2BAN_EOF' > /etc/fail2ban/jail.local
[DEFAULT]
bantime = 1h
findtime = 10m
maxretry = 5

[sshd]
enabled = true
port = ssh
filter = sshd
maxretry = 3

[nginx-http-auth]
enabled = true
filter = nginx-http-auth
port = http,https

[nginx-limit-req]
enabled = true
filter = nginx-limit-req
port = http,https
maxretry = 10
FAIL2BAN_EOF
    systemctl enable fail2ban >/dev/null 2>&1 || true
    systemctl restart fail2ban >/dev/null 2>&1 || true
    echo -e "${GREEN}✓ Fail2ban hardened for SSH and Nginx (jail.local)${NC}"
fi

echo -e "${YELLOW}Phase 2: Directory Setup & Source Sync${NC}"

mkdir -p /opt/prolead-meet
mkdir -p "$APP_DIR/bin"
mkdir -p "$APP_DIR/logs"
mkdir -p "$WEB_DIR"
chmod 755 /opt /opt/prolead-meet "$APP_DIR" /var/www "$WEB_DIR"
chown -R $USER:$GROUP "$APP_DIR"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Identify Backend Source
if [ -d "$SCRIPT_DIR/backend" ] && [ -f "$SCRIPT_DIR/backend/cmd/server/main.go" ]; then
    BACKEND_SRC="$SCRIPT_DIR/backend"
elif [ -f "$SCRIPT_DIR/cmd/server/main.go" ]; then
    BACKEND_SRC="$SCRIPT_DIR"
else
    BACKEND_SRC="/home/afari/Projects/promentor system/prolead meet/backend"
fi

# Identify Frontend Source
if [ -d "$SCRIPT_DIR/frontend" ] && [ -f "$SCRIPT_DIR/frontend/package.json" ]; then
    FRONTEND_SRC="$SCRIPT_DIR/frontend"
else
    FRONTEND_SRC="/home/afari/Projects/promentor system/prolead meet/frontend"
fi

echo -e "${GREEN}✓ Backend Source:  $BACKEND_SRC${NC}"
echo -e "${GREEN}✓ Frontend Source: $FRONTEND_SRC${NC}"

# Sync Backend Code
echo -e "${YELLOW}Syncing backend files to $APP_DIR...${NC}"
rsync -a \
    --exclude='bin' \
    --exclude='bin/**' \
    --exclude='.git' \
    --exclude='.env*' \
    --exclude='*.db*' \
    --exclude='logs' \
    "$BACKEND_SRC/" "$APP_DIR/"
chown -R $USER:$GROUP "$APP_DIR"

echo -e "${YELLOW}Phase 3: Production Environment Configuration${NC}"

# Auto-detect Public IP for WebRTC NAT traversal
DETECTED_PUBLIC_IP=$(curl -s -4 --max-time 3 ifconfig.me 2>/dev/null || curl -s -4 --max-time 3 icanhazip.com 2>/dev/null || curl -s -4 --max-time 3 api.ipify.org 2>/dev/null || echo "")

# Synchronize TOKEN_SECRET with ProMentor's PROLEAD_MEET_SECRET if present
SYNCED_TOKEN_SECRET=""
if [ -f "/opt/promentor/backend/.env" ]; then
    SYNCED_TOKEN_SECRET=$(grep -E "^PROLEAD_MEET_SECRET=" /opt/promentor/backend/.env 2>/dev/null | cut -d= -f2- | tr -d '"'\'' ' || true)
fi

if [ ! -f "$APP_DIR/.env" ]; then
    echo -e "${YELLOW}Creating production .env for ProLead Meet...${NC}"
    AUTH_SECRET=$(openssl rand -hex 32 2>/dev/null || echo "pl_auth_secret_$(date +%s)")
    TOKEN_SECRET=${SYNCED_TOKEN_SECRET:-$(openssl rand -hex 32 2>/dev/null || echo "pl_token_secret_$(date +%s)")}
    WEBHOOK_SECRET=$(openssl rand -hex 32 2>/dev/null || echo "pl_webhook_secret_$(date +%s)")
    TURN_SECRET=$(openssl rand -hex 32 2>/dev/null || echo "pl_turn_secret_$(date +%s)")

    cat << EOF > "$APP_DIR/.env"
# ProLead Meet Production Environment
PROLEAD_ENV=production
PORT=$BACKEND_PORT
PROLEAD_ALLOWED_ORIGIN=$PROLEAD_ALLOWED_ORIGIN

# Database
DB_DRIVER=sqlite
DB_PATH=$APP_DIR/prolead.db

# Cryptographic Keys
AUTH_SECRET=$AUTH_SECRET
TOKEN_SECRET=$TOKEN_SECRET
WEBHOOK_SECRET=$WEBHOOK_SECRET
TURN_SECRET=$TURN_SECRET

# WebRTC & Media SFU Traversal
TURN_HOST=$DEFAULT_DOMAIN
PUBLIC_IP=$DETECTED_PUBLIC_IP
UDP_PORT_MIN=50000
UDP_PORT_MAX=50100

# ProLead Logger
PROLEAD_LOGGER_URL=http://localhost:8090
PROLEAD_LOGGER_SERVICE=prolead-meet
PROLEAD_LOGGER_API_KEY=pl_live_e15feddd8fa93667fc56e30d0eea81fb
PROLEAD_LOGGER_ENABLED=true
EOF
    chown $USER:$GROUP "$APP_DIR/.env"
    chmod 600 "$APP_DIR/.env"
    echo -e "${GREEN}✓ Generated secure production .env at $APP_DIR/.env (Public IP: ${DETECTED_PUBLIC_IP:-N/A})${NC}"
else
    echo -e "${GREEN}✓ Preserving existing .env at $APP_DIR/.env${NC}"
    # Synchronize token secret with ProMentor if needed
    if [ -n "$SYNCED_TOKEN_SECRET" ]; then
        sed -i "s|^TOKEN_SECRET=.*|TOKEN_SECRET=$SYNCED_TOKEN_SECRET|g" "$APP_DIR/.env"
        echo -e "${GREEN}✓ Synchronized TOKEN_SECRET with ProMentor PROLEAD_MEET_SECRET${NC}"
    fi
    if [ -n "$DETECTED_PUBLIC_IP" ] && ! grep -q "^PUBLIC_IP=[0-9]" "$APP_DIR/.env" 2>/dev/null; then
        sed -i "s|^PUBLIC_IP=.*|PUBLIC_IP=$DETECTED_PUBLIC_IP|g" "$APP_DIR/.env"
    fi
    # Ensure allowed origins include promentor domains
    if ! grep -q "getpromentor.com" "$APP_DIR/.env" 2>/dev/null; then
        sed -i "s|PROLEAD_ALLOWED_ORIGIN=.*|PROLEAD_ALLOWED_ORIGIN=$PROLEAD_ALLOWED_ORIGIN|g" "$APP_DIR/.env"
        echo -e "${GREEN}✓ Updated PROLEAD_ALLOWED_ORIGIN in existing .env${NC}"
    fi
fi

echo -e "${YELLOW}Phase 4: Compiling Backend (Go Binary Build)${NC}"

export PATH=$PATH:/usr/local/go/bin
sudo -u $USER bash -c "cd '$APP_DIR' && env PATH=\"\$PATH:/usr/local/go/bin\" go mod tidy"
sudo -u $USER bash -c "cd '$APP_DIR' && env PATH=\"\$PATH:/usr/local/go/bin\" go build -ldflags='-s -w' -o bin/server ./cmd/server"
chmod +x "$APP_DIR/bin/server"
echo -e "${GREEN}✓ ProLead Meet binary compiled: $APP_DIR/bin/server${NC}"

echo -e "${YELLOW}Phase 4.5: SQLite WAL Online Automated Backup Configuration${NC}"
mkdir -p /var/backups/prolead_meet
cat << 'BACKUP_SQLITE_EOF' > "$APP_DIR/backup_sqlite.sh"
#!/usr/bin/env bash
set -euo pipefail
BACKUP_DIR="/var/backups/prolead_meet"
RETENTION_DAYS=7
TIMESTAMP=$(date +%Y%m%d_%H%M%S)
BACKUP_FILE="$BACKUP_DIR/prolead_meet_${TIMESTAMP}.db"
DB_SOURCE="/opt/prolead-meet/backend/prolead.db"
[ -f "/opt/prolead-meet/database.sqlite" ] && DB_SOURCE="/opt/prolead-meet/database.sqlite"
[ -f "/opt/prolead-meet/backend/meet.db" ] && DB_SOURCE="/opt/prolead-meet/backend/meet.db"

mkdir -p "$BACKUP_DIR"
if [ -f "$DB_SOURCE" ]; then
    sqlite3 "$DB_SOURCE" ".backup '$BACKUP_FILE'"
    gzip -f "$BACKUP_FILE"
    find "$BACKUP_DIR" -name "*.db.gz" -type f -mtime +$RETENTION_DAYS -delete
    echo "[$(date)] SQLite online backup completed: ${BACKUP_FILE}.gz"

    # Off-site backup sync (if RCLONE_REMOTE is configured in /opt/prolead-meet/.env)
    if [ -f "/opt/prolead-meet/.env" ]; then
        RCLONE_TARGET=$(grep -E "^RCLONE_REMOTE=" /opt/prolead-meet/.env 2>/dev/null | cut -d= -f2- | tr -d '"'\'' ')
        if [ -n "$RCLONE_TARGET" ] && command -v rclone &>/dev/null; then
            rclone copy "${BACKUP_FILE}.gz" "$RCLONE_TARGET" >> /opt/prolead-meet/logs/backup.log 2>&1 || true
            echo "[$(date)] Synced SQLite backup to off-site remote: $RCLONE_TARGET"
        fi
    fi
fi
BACKUP_SQLITE_EOF

chmod +x "$APP_DIR/backup_sqlite.sh"
CRON_JOB="0 3 * * * /bin/bash $APP_DIR/backup_sqlite.sh >> /var/log/prolead_meet_backup.log 2>&1"
(crontab -l 2>/dev/null | grep -v "backup_sqlite.sh" ; echo "$CRON_JOB") | crontab -
echo -e "${GREEN}✓ SQLite online automated backup configured (03:00 AM UTC)${NC}"

echo -e "${YELLOW}Phase 5: Building Frontend Angular SPA${NC}"

BUILD_TMP="/opt/prolead-meet/frontend-build"
mkdir -p "$BUILD_TMP"
chown -R $USER:$GROUP "$BUILD_TMP"

rsync -a \
    --exclude='node_modules' \
    --exclude='dist' \
    --exclude='.angular' \
    "$FRONTEND_SRC/" "$BUILD_TMP/"
chown -R $USER:$GROUP "$BUILD_TMP"

sudo -u $USER bash -c "cd '$BUILD_TMP' && env PATH=\"\$PATH\" npm ci || env PATH=\"\$PATH\" npm install"
sudo -u $USER bash -c "cd '$BUILD_TMP' && env PATH=\"\$PATH\" npm run build -- --configuration=production"

DIST_DIR=""
for candidate in \
    "$BUILD_TMP/dist/frontend/browser" \
    "$BUILD_TMP/dist/frontend" \
    "$BUILD_TMP/dist/browser" \
    "$BUILD_TMP/dist"; do
    if [ -f "$candidate/index.html" ]; then
        DIST_DIR="$candidate"
        break
    fi
done

if [ -z "$DIST_DIR" ] || [ ! -f "$DIST_DIR/index.html" ]; then
    echo -e "${RED}Error: ProLead Meet Angular build output not found.${NC}"
    exit 1
fi

echo -e "${GREEN}✓ Build artifacts found at: $DIST_DIR${NC}"
rsync -a --delete "$DIST_DIR/" "$WEB_DIR/"
chown -R www-data:www-data "$WEB_DIR"
chmod -R 755 "$WEB_DIR"
echo -e "${GREEN}✓ Static assets deployed to $WEB_DIR${NC}"

echo -e "${YELLOW}Phase 6: Systemd Service Configuration${NC}"

cat << EOF > /etc/systemd/system/$APP_NAME.service
[Unit]
Description=ProLead Meet Live Conferencing & SFU Engine
After=network.target

[Service]
Type=simple
User=$USER
Group=$GROUP
WorkingDirectory=$APP_DIR
EnvironmentFile=$APP_DIR/.env
Environment="PORT=$BACKEND_PORT"
ExecStart=$APP_DIR/bin/server
Restart=always
RestartSec=3
StandardOutput=journal
StandardError=journal
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable $APP_NAME
systemctl restart $APP_NAME
echo -e "${GREEN}✓ Systemd service $APP_NAME active on Port $BACKEND_PORT${NC}"

echo -e "${YELLOW}Phase 6.5: Configuring Coturn STUN/TURN Media Relay Server${NC}"
TURN_CONF="/etc/turnserver.conf"
TURN_SEC=$(grep -E "^TURN_SECRET=" "$APP_DIR/.env" | cut -d= -f2- | tr -d '"'\'' ')

EXTERNAL_IP_DIRECTIVE=""
if [ -n "$DETECTED_PUBLIC_IP" ]; then
    EXTERNAL_IP_DIRECTIVE="external-ip=$DETECTED_PUBLIC_IP"
fi

cat << COTURN_EOF > "$TURN_CONF"
# Coturn configuration for ProLead Meet
listening-port=3478
tls-listening-port=5349
realm=$DEFAULT_DOMAIN
server-name=$DEFAULT_DOMAIN
fingerprint
lt-cred-mech
use-auth-secret
static-auth-secret=${TURN_SEC:-prolead_turn_secret_auth_token_2026_xyz}
min-port=49152
max-port=65535
$EXTERNAL_IP_DIRECTIVE
no-multicast-peers
no-cli
log-file=/var/log/turnserver.log
verbose
COTURN_EOF

if [ -f "/etc/default/coturn" ]; then
    sed -i 's/^#*TURNSERVER_ENABLED=.*/TURNSERVER_ENABLED=1/' /etc/default/coturn
fi

systemctl enable coturn >/dev/null 2>&1 || true
systemctl restart coturn >/dev/null 2>&1 || true
echo -e "${GREEN}✓ Coturn STUN/TURN server active on port 3478 (UDP/TCP) with dynamic HMAC-SHA256 tokens${NC}"

echo -e "${YELLOW}Phase 7: Nginx Web Server & SSL Configuration${NC}"

read -p "Do you want to configure Nginx with SSL for $DEFAULT_DOMAIN? (y/n) [default: y]: " SETUP_SSL
SETUP_SSL=${SETUP_SSL:-y}

if [ "$SETUP_SSL" = "y" ]; then
    read -p "Enter Meet Domain (e.g. $DEFAULT_DOMAIN): " MEET_DOMAIN
    MEET_DOMAIN=${MEET_DOMAIN:-$DEFAULT_DOMAIN}

    mkdir -p "/etc/nginx/ssl/$MEET_DOMAIN"

    if [ ! -f "/etc/nginx/ssl/$MEET_DOMAIN/cert.pem" ]; then
        echo "Please paste your SSL Certificate (Cloudflare Origin Cert or Let's Encrypt fullchain.pem), then press Ctrl+D:"
        cat > "/etc/nginx/ssl/$MEET_DOMAIN/cert.pem"
    else
        echo -e "${GREEN}✓ SSL Certificate found at /etc/nginx/ssl/$MEET_DOMAIN/cert.pem${NC}"
    fi

    if [ ! -f "/etc/nginx/ssl/$MEET_DOMAIN/key.pem" ]; then
        echo "Please paste your SSL Private Key (key.pem or privkey.pem), then press Ctrl+D:"
        cat > "/etc/nginx/ssl/$MEET_DOMAIN/key.pem"
    else
        echo -e "${GREEN}✓ SSL Private Key found at /etc/nginx/ssl/$MEET_DOMAIN/key.pem${NC}"
    fi

    chmod 600 "/etc/nginx/ssl/$MEET_DOMAIN/key.pem"

    cat << EOF > /etc/nginx/sites-available/$APP_NAME
server {
    listen 80;
    server_name $MEET_DOMAIN;
    server_tokens off;

    # Drop direct IP scans
    if (\$host ~* "^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}$") {
        return 444;
    }

    return 301 https://\$host\$request_uri;
}

server {
    listen 443 ssl http2;
    server_name $MEET_DOMAIN;
    server_tokens off;

    # Drop direct IP scans
    if (\$host ~* "^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}$") {
        return 444;
    }

    access_log /var/log/nginx/access.log combined;
    error_log /var/log/nginx/error.log warn;

    ssl_certificate /etc/nginx/ssl/$MEET_DOMAIN/cert.pem;
    ssl_certificate_key /etc/nginx/ssl/$MEET_DOMAIN/key.pem;
    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_prefer_server_ciphers on;
    ssl_ciphers 'ECDHE-ECDSA-AES128-GCM-SHA256:ECDHE-RSA-AES128-GCM-SHA256:ECDHE-ECDSA-AES256-GCM-SHA384:ECDHE-RSA-AES256-GCM-SHA384:DHE-RSA-AES128-GCM-SHA256:DHE-RSA-AES256-GCM-SHA384';

    # WebRTC Permissions Policy & Embed-safe framing for ProMentor
    add_header Permissions-Policy "camera=(self), microphone=(self), display-capture=(self), autoplay=(self)" always;
    add_header X-Content-Type-Options "nosniff" always;
    add_header Content-Security-Policy "frame-ancestors 'self' https://getpromentor.com https://*.getpromentor.com;" always;
    add_header Strict-Transport-Security "max-age=31536000; includeSubDomains; preload" always;

    root $WEB_DIR;
    index index.html;

    # Compression
    gzip on;
    gzip_vary on;
    gzip_types text/plain text/css text/xml application/json application/javascript application/rss+xml image/svg+xml;

    # SPA routing - redirect non-file requests to index.html
    location / {
        try_files \$uri \$uri/ /index.html;
        add_header Cache-Control "no-cache, no-store, must-revalidate";
    }

    # Static assets long-term cache
    location ~* \.(?:ico|css|js|gif|jpe?g|png|woff2?|eot|ttf|svg|webp|avif)$ {
        expires 1y;
        add_header Cache-Control "public, max-age=31536000, immutable";
        access_log off;
    }

    # Health Check endpoint
    location = /health {
        proxy_pass http://127.0.0.1:$BACKEND_PORT/health;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_read_timeout 5s;
    }

    # REST API endpoints
    location /api/ {
        proxy_pass http://127.0.0.1:$BACKEND_PORT/api/;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_read_timeout 30s;
    }

    # WebSocket Signaling (Pion SFU Hub)
    location /ws {
        proxy_pass http://127.0.0.1:$BACKEND_PORT/ws;
        proxy_http_version 1.1;
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_read_timeout 86400s;
        proxy_send_timeout 86400s;
    }
}
EOF
else
    cat << EOF > /etc/nginx/sites-available/$APP_NAME
server {
    listen 80;
    server_name _;

    root $WEB_DIR;
    index index.html;

    location / {
        try_files \$uri \$uri/ /index.html;
    }

    location = /health {
        proxy_pass http://127.0.0.1:$BACKEND_PORT/health;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
    }

    location /api/ {
        proxy_pass http://127.0.0.1:$BACKEND_PORT/api/;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
    }

    location /ws {
        proxy_pass http://127.0.0.1:$BACKEND_PORT/ws;
        proxy_http_version 1.1;
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host \$host;
        proxy_read_timeout 86400s;
    }
}
EOF
fi

ln -sf /etc/nginx/sites-available/$APP_NAME /etc/nginx/sites-enabled/
nginx -t && systemctl reload nginx || systemctl restart nginx
echo -e "${GREEN}✓ Nginx configured for $MEET_DOMAIN${NC}"

echo -e "${YELLOW}Phase 8: HTTP/HTTPS, WebRTC & Coturn Firewall Configuration (UFW)${NC}"

read -p "Do you want to configure UFW firewall for HTTP/HTTPS, WebRTC media ports & Coturn? (y/n) [default: y]: " SETUP_UFW
SETUP_UFW=${SETUP_UFW:-y}
if [ "$SETUP_UFW" = "y" ]; then
    ufw allow 80/tcp comment 'ProLead Meet HTTP'
    ufw allow 443/tcp comment 'ProLead Meet HTTPS & WSS'
    ufw allow 50000:50100/udp comment 'ProLead Meet WebRTC SFU Media'
    ufw allow 3478/tcp comment 'Coturn STUN/TURN TCP'
    ufw allow 3478/udp comment 'Coturn STUN/TURN UDP'
    ufw allow 5349/tcp comment 'Coturn TURNS TLS'
    ufw allow 5349/udp comment 'Coturn TURNS DTLS'
    ufw allow 49152:65535/udp comment 'Coturn Media Relay Ports'
    echo -e "${GREEN}✓ UFW Firewall: Opened 80/443 (TCP), WebRTC SFU (50000-50100/udp), and Coturn STUN/TURN relay ports.${NC}"
    echo -e "${YELLOW}Note: Ensure your cloud provider's Security Group / Firewall also allows: 80/tcp, 443/tcp, 3478/tcp+udp, 5349/tcp+udp, 50000:50100/udp, 49152:65535/udp.${NC}"
fi

echo ""
echo -e "${BLUE}================================================================${NC}"
echo -e "${GREEN}${BOLD}✓ ProLead Meet Production Deployment Completed Successfully!   ${NC}"
echo -e "${BLUE}================================================================${NC}"
echo -e "${CYAN}Conferencing URL: ${NC} https://$DEFAULT_DOMAIN"
echo -e "${CYAN}Signaling WS:     ${NC} wss://$DEFAULT_DOMAIN/ws"
echo -e "${CYAN}REST API:         ${NC} https://$DEFAULT_DOMAIN/api/v1"
echo -e "${CYAN}Service Status:   ${NC} sudo systemctl status $APP_NAME"
echo -e "${CYAN}Live Logs:        ${NC} sudo journalctl -u $APP_NAME -f"
echo ""
