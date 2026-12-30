package websocket

import (
	"crypto/tls"
	"net"
	"net/http"
	"strconv"

	"gnt-cc/config"

	"github.com/gorilla/websocket"
	log "github.com/sirupsen/logrus"
)

func checkAndLogMessage(msgType int) {
	var typeStr string
	switch msgType {
	case websocket.BinaryMessage:
		typeStr = "binary"
	case websocket.TextMessage:
		typeStr = "text"
	case websocket.PingMessage:
		typeStr = "ping"
	case websocket.PongMessage:
		typeStr = "pong"
	case websocket.CloseMessage:
		typeStr = "close"
	}
	log.Debugf("Websocket: received message type '%s'", typeStr)
}

// dialBackend connects to the instance console on its primary node. When the
// instance's VNC endpoint has TLS enabled (Ganeti hvparam vnc_tls), the
// connection is TLS; the certificate verification setting mirrors the
// cluster-wide rapiConfig.skipCertificateVerify, since both certs are issued
// by the same cluster CA.
//
// Clusters enabling vnc_x509_verify require a client certificate from the
// connecting peer, which gnt-cc does not present; the TLS handshake fails
// immediately for those instances. That is surfaced as a "console target
// unreachable" log entry rather than a silent hang.
func dialBackend(useTLS, skipCertificateVerify bool, addr string) (net.Conn, error) {
	if !useTLS {
		return net.Dial("tcp", addr)
	}
	return tls.Dial("tcp", addr, &tls.Config{
		InsecureSkipVerify: skipCertificateVerify,
	})
}

func PassThrough(w http.ResponseWriter, r *http.Request, host string, port int, useTLS bool) error {
	log.Debug("Upgrading connection to websocket")

	var upgrader = websocket.Upgrader{
		ReadBufferSize:    1024,
		WriteBufferSize:   1024,
		Subprotocols:      []string{"binary"},
		EnableCompression: false,
	}

	// origin check is done by gin
	upgrader.CheckOrigin = func(r *http.Request) bool {
		return true
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		// misbehaving HTTP client (bad handshake) or a broken
		// intermediate proxy
		log.WithFields(log.Fields{"ip": r.RemoteAddr}).
			Warnf("websocket upgrade failed: %s", err)
		return err
	}

	remoteSrv, err := dialBackend(useTLS, config.Get().RapiConfig.SkipCertificateVerify, host+":"+strconv.Itoa(port))
	if err != nil {
		// backend problem: node unreachable or console port closed
		log.WithFields(log.Fields{"node": host, "port": port}).
			Warnf("console target unreachable: %s", err)
		conn.Close()
		return err
	}

	go func() {
		defer remoteSrv.Close()
		defer conn.Close()
		counter := 0
		for {
			counter++
			log.Debugf("node->gnt-cc: Loop #%d", counter)
			buf := make([]byte, 1024)
			size, err := remoteSrv.Read(buf)
			if err != nil {
				// EOF = console session ended (instance shut down or
				// node closed the socket); that is routine, not a
				// backend problem
				log.Debugf("node->gnt-cc: remote socket closed: %s", err)
				return
			}
			data := buf[:size]
			log.Debugf("node->gnt-cc: Writing %d Bytes to websocket", len(data))
			err = conn.WriteMessage(websocket.BinaryMessage, data)
			if err != nil {
				// the client vanished mid-session; the console is now
				// dead, which the operator may want to know about
				log.WithFields(log.Fields{
					"node": host,
					"port": port,
				}).Warnf("console: failed to write to client: %s", err)
				return
			}
		}
	}()

	go func() {
		defer remoteSrv.Close()
		defer conn.Close()
		counter := 0
		for {
			counter++
			log.Debugf("gnt-cc->node: Loop #%d", counter)
			msgType, message, err := conn.ReadMessage()
			if err != nil {
				// browser tab closed or connection dropped: routine
				// client disconnect, not a misbehaving client
				log.Debugf("gnt-cc->node: client disconnected: %s", err)
				return
			}
			checkAndLogMessage(msgType)
			log.Debugf("gnt-cc->node: Writing %d Bytes to remote socket", len(message))
			_, err = remoteSrv.Write(message)
			if err != nil {
				log.WithFields(log.Fields{"node": host}).
					Debugf("console: remote target write failed: %s", err)
				return
			}
		}
	}()

	return nil
}
