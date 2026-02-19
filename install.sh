#!/bin/bash

# --- 18Dey-Tunnel Installer ---
# Created by ReasModeUs

RED='\033[0;31m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
NC='\033[0m'

WORKDIR="/opt/18dey-tunnel"
BIN="18dey-tunnel"
SERVICE="18dey.service"

if [ "$EUID" -ne 0 ]; then
    echo "Run as root."
    exit 1
fi

prepare() {
    apt-get update -qq && apt-get install -y wget curl git openssl tar >/dev/null
    if ! command -v go &>/dev/null; then
        wget -q https://go.dev/dl/go1.21.5.linux-amd64.tar.gz
        tar -C /usr/local -xzf go1.21.5.linux-amd64.tar.gz
        export PATH=$PATH:/usr/local/go/bin
    fi
}

build() {
    mkdir -p $WORKDIR && cd $WORKDIR
    if [ ! -f "main.go" ]; then
        wget -q https://raw.githubusercontent.com/ReasModeUs/18Dey-Tunnel/main/main.go
    fi
    /usr/local/go/bin/go mod init 18dey 2>/dev/null
    /usr/local/go/bin/go get github.com/gorilla/websocket github.com/hashicorp/yamux
    /usr/local/go/bin/go build -ldflags="-s -w" -o $BIN main.go
}

setup_iran() {
    echo -e "${GREEN}Config Iran Server...${NC}"
    read -p "Port (443): " PORT; PORT=${PORT:-443}
    read -p "Token: " TOKEN
    read -p "Path (/18dey): " PATH_URL; PATH_URL=${PATH_URL:-/18dey}

    echo "1) Use existing SSL (MXP-SSL)"
    echo "2) Generate Self-Signed"
    read -p "Select: " SSL_OPT
    if [ "$SSL_OPT" == "1" ]; then
        read -e -p "Full path to Cert (.crt): " CRT
        read -e -p "Full path to Key (.key): " KEY
        ln -sf $CRT $WORKDIR/server.crt
        ln -sf $KEY $WORKDIR/server.key
    else
        openssl req -new -newkey rsa:2048 -days 3650 -nodes -x509 \
            -keyout $WORKDIR/server.key -out $WORKDIR/server.crt \
            -subj "/CN=www.google.com" >/dev/null 2>&1
    fi

    cat <<EOF > /etc/systemd/system/$SERVICE
[Unit]
Description=18Dey Tunnel Bridge
After=network.target

[Service]
ExecStart=$WORKDIR/$BIN -mode server -listen :$PORT -secret "$TOKEN" -path "$PATH_URL" -cert server.crt -key server.key
Restart=always
WorkingDirectory=$WORKDIR

[Install]
WantedBy=multi-user.target
EOF
}

setup_kharej() {
    echo -e "${GREEN}Config Kharej Server...${NC}"
    read -p "Iran IP: " IP
    read -p "Iran Port (443): " PORT; PORT=${PORT:-443}
    read -p "Token: " TOKEN
    read -p "Path: " PATH_URL; PATH_URL=${PATH_URL:-/18dey}
    read -p "Local Inbound (127.0.0.1:2083): " LOCAL; LOCAL=${LOCAL:-127.0.0.1:2083}

    cat <<EOF > /etc/systemd/system/$SERVICE
[Unit]
Description=18Dey Tunnel Upstream
After=network.target

[Service]
ExecStart=$WORKDIR/$BIN -mode client -target "$IP:$PORT" -local "$LOCAL" -secret "$TOKEN" -path "$PATH_URL"
Restart=always
WorkingDirectory=$WORKDIR

[Install]
WantedBy=multi-user.target
EOF
}

clear
echo -e "${BLUE}18Dey-Tunnel Installer by ReasModeUs${NC}"
echo "1) Iran"
echo "2) Kharej"
echo "3) Uninstall"
read -p "Select: " OPT

case $OPT in
    1) prepare; build; setup_iran ;;
    2) prepare; build; setup_kharej ;;
    3) systemctl stop $SERVICE; rm /etc/systemd/system/$SERVICE; rm -rf $WORKDIR; exit ;;
esac

systemctl daemon-reload && systemctl enable --now $SERVICE
echo -e "${GREEN}Done.${NC}"