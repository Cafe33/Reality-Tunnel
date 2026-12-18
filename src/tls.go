package main

import (
	"crypto/tls"
	"net"
)

type linkDialer = tls.Dialer

func newLinkDialer(d tls.Dialer) (*linkDialer, error) { d.NetDialer.Control = tuneTCP; return &d, nil }
func listenTLS(addr string, cfg *tls.Config) (net.Listener, error) {
	l, e := linkTCP(addr)
	if e != nil {
		return nil, e
	}
	return tls.NewListener(l, cfg), nil
}
