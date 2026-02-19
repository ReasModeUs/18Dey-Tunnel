package main

import (
	"crypto/tls"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"
)

var tunnelSession *yamux.Session

type Config struct {
	Mode   string
	Listen string
	Target string
	Local  string
	Path   string
	Secret string
	Cert   string
	Key    string
}

func main() {
	cfg := Config{}
	flag.StringVar(&cfg.Mode, "mode", "server", "Mode: server or client")
	flag.StringVar(&cfg.Listen, "listen", ":443", "Listen address")
	flag.StringVar(&cfg.Target, "target", "", "Remote Bridge Address")
	flag.StringVar(&cfg.Local, "local", "127.0.0.1:2083", "Local Inbound Port")
	flag.StringVar(&cfg.Path, "path", "/18dey", "WS Path")
	flag.StringVar(&cfg.Secret, "secret", "", "Auth Token")
	flag.StringVar(&cfg.Cert, "cert", "", "Cert File")
	flag.StringVar(&cfg.Key, "key", "", "Key File")
	flag.Parse()

	if cfg.Mode == "server" {
		runBridge(cfg)
	} else {
		runUpstream(cfg)
	}
}

func runBridge(cfg Config) {
	log.Printf("[18Dey] Bridge Server on %s%s", cfg.Listen, cfg.Path)

	http.HandleFunc(cfg.Path, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != cfg.Secret {
			http.Redirect(w, r, "https://google.com", 302)
			return
		}
		upgrader := websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		session, _ := yamux.Server(&wsStream{Conn: conn}, nil)
		tunnelSession = session
		log.Println("[18Dey] Upstream Connected!")
		select {}
	})

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if tunnelSession == nil || tunnelSession.IsClosed() {
			http.Error(w, "Bridge Not Ready", 503)
			return
		}
		hj, ok := w.(http.Hijacker)
		if !ok {
			return
		}
		userConn, _, _ := hj.Hijack()
		stream, err := tunnelSession.Open()
		if err != nil {
			userConn.Close()
			return
		}
		go pipe(userConn, stream)
		pipe(stream, userConn)
	})

	log.Fatal(http.ListenAndServeTLS(cfg.Listen, cfg.Cert, cfg.Key, nil))
}

func runUpstream(cfg Config) {
	url := "wss://" + cfg.Target + cfg.Path
	log.Printf("[18Dey] Connecting to %s", url)
	tlsCfg := &tls.Config{InsecureSkipVerify: true}

	for {
		dialer := websocket.Dialer{TLSClientConfig: tlsCfg}
		headers := http.Header{"Authorization": []string{cfg.Secret}}
		conn, _, err := dialer.Dial(url, headers)
		if err != nil {
			time.Sleep(3 * time.Second)
			continue
		}
		session, _ := yamux.Client(&wsStream{Conn: conn}, nil)
		log.Println("[18Dey] Connected to Iran!")
		for {
			stream, err := session.Accept()
			if err != nil {
				break
			}
			go func(remote net.Conn) {
				local, err := net.Dial("tcp", cfg.Local)
				if err != nil {
					remote.Close()
					return
				}
				go pipe(remote, local)
				pipe(local, remote)
			}(stream)
		}
	}
}

func pipe(dst io.WriteCloser, src io.ReadCloser) {
	defer dst.Close()
	defer src.Close()
	io.Copy(dst, src)
}

type wsStream struct {
	*websocket.Conn
	rBuff []byte
}

func (c *wsStream) Read(b []byte) (int, error) {
	if len(c.rBuff) > 0 {
		n := copy(b, c.rBuff)
		c.rBuff = c.rBuff[n:]
		return n, nil
	}
	_, msg, err := c.Conn.ReadMessage()
	if err != nil {
		return 0, err
	}
	n := copy(b, msg)
	if n < len(msg) {
		c.rBuff = msg[n:]
	}
	return n, nil
}

func (c *wsStream) Write(b []byte) (int, error) {
	err := c.Conn.WriteMessage(websocket.BinaryMessage, b)
	return len(b), err
}
