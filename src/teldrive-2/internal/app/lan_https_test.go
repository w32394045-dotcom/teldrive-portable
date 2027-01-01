package app

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/tgdrive/teldrive/v2/internal/lanaccess"
)

func TestLANHTTPSStartServesWithGeneratedTrust(t *testing.T) {
	store := newTestLANStore(t)
	server := newLANHTTPS(store, t.TempDir(), nil)
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("lan-https-ok"))
	})
	if err := server.Start(context.Background(), handler, "127.0.0.1:18920"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}()
	if !store.HTTPSRunning() || store.HTTPSPort() <= 0 {
		t.Fatalf("HTTPS state not running: running=%v port=%d", store.HTTPSRunning(), store.HTTPSPort())
	}
	caPEM, err := os.ReadFile(server.caCertPath())
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		t.Fatal("invalid generated CA")
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{
		RootCAs:    roots,
		ServerName: "127.0.0.1",
		MinVersion: tls.VersionTLS12,
	}}}
	response, err := client.Get("https://127.0.0.1:" + strconv.Itoa(store.HTTPSPort()) + "/")
	if err != nil {
		t.Fatalf("trusted GET: %v", err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if string(body) != "lan-https-ok" {
		t.Fatalf("body = %q", body)
	}
}

func newTestLANStore(t *testing.T) *lanaccess.Store {
	t.Helper()
	store := lanaccess.NewStore(lanaccess.DefaultPath(t.TempDir()), nil)
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	if err := store.SetNetworkEnabled(true); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestLANHTTPSGeneratesTrustedCertificate(t *testing.T) {
	store := newTestLANStore(t)
	dir := t.TempDir()
	server := newLANHTTPS(store, dir, nil)
	if err := server.ensureCertificates(); err != nil {
		t.Fatalf("ensureCertificates: %v", err)
	}
	caPEM, err := os.ReadFile(server.caCertPath())
	if err != nil {
		t.Fatalf("read CA: %v", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		t.Fatal("generated CA is not valid PEM")
	}
	caCert, err := readCertificate(server.caCertPath())
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := readCertificate(filepath.Join(dir, "tls", "server.crt"))
	if err != nil {
		t.Fatal(err)
	}
	if err := leaf.CheckSignatureFrom(caCert); err != nil {
		t.Fatalf("leaf is not signed by the generated CA: %v", err)
	}
	if !certificateCovers(leaf, lanCertificateIPs()) {
		t.Fatalf("leaf %v does not cover current LAN addresses %v", leaf.IPAddresses, lanCertificateIPs())
	}
	if lifetime := time.Until(leaf.NotAfter); lifetime <= 0 || lifetime > 398*24*time.Hour {
		t.Fatalf("leaf lifetime %v should be inside the 398-day cap", lifetime)
	}

	certificate, err := tls.LoadX509KeyPair(
		filepath.Join(dir, "tls", "server.crt"),
		filepath.Join(dir, "tls", "server.key"),
	)
	if err != nil {
		t.Fatalf("load server key pair: %v", err)
	}
	listener, port, err := listenLANHTTPS(0, 18900)
	if err != nil {
		t.Fatalf("listenLANHTTPS: %v", err)
	}
	tlsListener := tls.NewListener(listener, &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{certificate},
	})
	httpServer := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("trusted"))
	})}
	go func() { _ = httpServer.Serve(tlsListener) }()
	defer httpServer.Close()

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
		RootCAs:    roots,
		ServerName: "127.0.0.1",
		MinVersion: tls.VersionTLS12,
	}}}
	response, err := client.Get("https://127.0.0.1:" + strconv.Itoa(port) + "/")
	if err != nil {
		t.Fatalf("HTTPS request with generated CA failed: %v", err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if string(body) != "trusted" {
		t.Fatalf("HTTPS body = %q", body)
	}
}

func readCertificate(path string) (*x509.Certificate, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(content)
	if block == nil {
		return nil, os.ErrInvalid
	}
	return x509.ParseCertificate(block.Bytes)
}
