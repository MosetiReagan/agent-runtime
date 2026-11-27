// Package protocol defines bounded authenticated host/guest HTTP-over-vsock RPC.
package protocol

import (
	"bufio"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

const Version = "1"
const MaxBody = 12 << 20
const MaxFile = 8 << 20

func Authenticate(w http.ResponseWriter, r *http.Request, token string) bool {
	provided := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if len(token) < 32 || len(provided) != len(token) || subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
		http.Error(w, "unauthorized", 401)
		return false
	}
	if r.Header.Get("X-Protocol-Version") != Version {
		http.Error(w, "unsupported protocol", 426)
		return false
	}
	return true
}
func Decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBody)
	defer r.Body.Close()
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return e
	}
	var extra any
	if e := d.Decode(&extra); e != io.EOF {
		return errors.New("trailing JSON")
	}
	return nil
}
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

type Client struct {
	HTTP  *http.Client
	Token string
}

func NewClient(socketPath, token string) *Client {
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		d := net.Dialer{Timeout: 3 * time.Second}
		c, e := d.DialContext(ctx, "unix", socketPath)
		if e != nil {
			return nil, e
		}
		c.SetDeadline(time.Now().Add(3 * time.Second))
		if _, e = io.WriteString(c, "CONNECT 1024\n"); e != nil {
			c.Close()
			return nil, e
		}
		reader := bufio.NewReaderSize(c, 128)
		line, e := reader.ReadString('\n')
		if e != nil || len(line) > 128 || !strings.HasPrefix(line, "OK ") {
			c.Close()
			return nil, fmt.Errorf("vsock handshake failed")
		}
		c.SetDeadline(time.Time{})
		return &bufferedConn{Conn: c, r: reader}, nil
	}}
	return &Client{HTTP: &http.Client{Transport: tr, Timeout: 310 * time.Second}, Token: token}
}

type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(b []byte) (int, error) { return c.r.Read(b) }
func (c *Client) Do(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	r, e := http.NewRequestWithContext(ctx, method, "http://guest"+path, body)
	if e != nil {
		return nil, e
	}
	r.Header.Set("Authorization", "Bearer "+c.Token)
	r.Header.Set("X-Protocol-Version", Version)
	r.Header.Set("Content-Type", "application/json")
	return c.HTTP.Do(r)
}
