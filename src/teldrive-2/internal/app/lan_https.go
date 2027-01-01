package app

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tgdrive/teldrive/v2/internal/lanaccess"
)

// lanHTTPS gives phones and tablets a real secure origin on the local network.
//
// A PWA cannot be installed and a service worker cannot run on
// http://192.168.x.x: Chrome only grants those on HTTPS or localhost. The
// listener below signs a leaf certificate for the current physical LAN
// addresses with a private CA kept in the data directory. After the owner
// installs that CA once on the phone, the HTTPS origin is fully trusted and
// the normal manifest/service-worker install flow works.
type lanHTTPS struct {
	store  *lanaccess.Store
	dir    string
	logger *slog.Logger

	mu       sync.Mutex
	server   *http.Server
	listener net.Listener
}

func newLANHTTPS(store *lanaccess.Store, dataDir string, logger *slog.Logger) *lanHTTPS {
	if logger == nil {
		logger = slog.Default()
	}
	return &lanHTTPS{store: store, dir: dataDir, logger: logger}
}

func (h *lanHTTPS) tlsDir() string { return filepath.Join(h.dir, "tls") }
func (h *lanHTTPS) caCertPath() string {
	return filepath.Join(h.tlsDir(), "ca.crt")
}

// Start binds the LAN HTTPS listener and serves the exact same application
// handler as HTTP. A failure here is reported but must not take down the
// ordinary HTTP server.
func (h *lanHTTPS) Start(ctx context.Context, handler http.Handler, httpAddress string) error {
	if h == nil || h.store == nil || handler == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.server != nil {
		return nil
	}
	if !h.store.NetworkEnabled() {
		return nil
	}
	if err := h.ensureCertificates(); err != nil {
		return fmt.Errorf("prepare LAN TLS certificates: %w", err)
	}
	certificate, err := tls.LoadX509KeyPair(
		filepath.Join(h.tlsDir(), "server.crt"),
		filepath.Join(h.tlsDir(), "server.key"),
	)
	if err != nil {
		return fmt.Errorf("load LAN TLS certificate: %w", err)
	}
	httpPort := 0
	if _, portValue, splitErr := net.SplitHostPort(strings.TrimSpace(httpAddress)); splitErr == nil {
		httpPort, _ = strconv.Atoi(portValue)
	}
	listener, port, err := listenLANHTTPS(h.store.HTTPSPort(), httpPort)
	if err != nil {
		return err
	}
	if h.store.HTTPSPort() != port {
		if err := h.store.SetHTTPSPort(port); err != nil {
			_ = listener.Close()
			return fmt.Errorf("persist LAN HTTPS port: %w", err)
		}
	}
	tlsListener := tls.NewListener(listener, &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{certificate},
	})
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	h.server = server
	h.listener = tlsListener
	h.store.SetHTTPSRunning(true)
	h.logger.Info("lan.https_started", "port", port)
	go func() {
		err := server.Serve(tlsListener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			h.logger.Error("lan.https_failed", "error", err)
		}
		h.store.SetHTTPSRunning(false)
	}()
	return nil
}

func (h *lanHTTPS) Shutdown(ctx context.Context) error {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	server := h.server
	h.server = nil
	h.listener = nil
	h.mu.Unlock()
	if server == nil {
		return nil
	}
	err := server.Shutdown(ctx)
	h.store.SetHTTPSRunning(false)
	return err
}

func listenLANHTTPS(storedPort, httpPort int) (net.Listener, int, error) {
	candidates := make([]int, 0, 60)
	if storedPort > 0 && storedPort != httpPort && storedPort <= 65535 {
		candidates = append(candidates, storedPort)
	}
	start := httpPort + 1
	if start < 1024 {
		start = 18788
	}
	if start == storedPort {
		start++
	}
	for port := start; port <= 65535 && len(candidates) < 64; port++ {
		if port == httpPort || port == storedPort {
			continue
		}
		candidates = append(candidates, port)
	}
	var lastErr error
	for _, port := range candidates {
		listener, err := net.Listen("tcp", "0.0.0.0:"+strconv.Itoa(port))
		if err == nil {
			return listener, port, nil
		}
		lastErr = err
	}
	return nil, 0, fmt.Errorf("no free port for LAN HTTPS: %w", lastErr)
}

// lanPWAURL is the trusted HTTPS address a phone should open to install the
// PWA. Empty when the HTTPS listener is not running.
func lanPWAURL(store *lanaccess.Store) string {
	if store == nil || !store.HTTPSRunning() || store.HTTPSPort() <= 0 {
		return ""
	}
	ip := localIPv4(interfaceIPv4s())
	if ip == "" {
		return ""
	}
	return "https://" + net.JoinHostPort(ip, strconv.Itoa(store.HTTPSPort())) + "/"
}

func (h *lanHTTPS) ensureCertificates() error {
	directory := h.tlsDir()
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	caCert, caKey, err := loadOrCreateCA(h.caCertPath(), filepath.Join(directory, "ca.key"))
	if err != nil {
		return err
	}
	required := lanCertificateIPs()
	serverCertPath := filepath.Join(directory, "server.crt")
	serverKeyPath := filepath.Join(directory, "server.key")
	if leaf, loadErr := loadLeafCertificate(serverCertPath, serverKeyPath); loadErr == nil &&
		time.Now().UTC().Before(leaf.NotAfter.AddDate(0, 0, -30)) &&
		leaf.CheckSignatureFrom(caCert) == nil &&
		certificateCovers(leaf, required) {
		return nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := randomSerial()
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "Teldrive Local Server", Organization: []string{"Teldrive"}},
		NotBefore:    now.Add(-time.Hour),
		// Keep the leaf inside the public 398-day cap too. The CA stays put;
		// ensureCertificates reissues this leaf in the last 30 days of its life,
		// so the phone does not have to install the CA again.
		NotAfter:    now.AddDate(0, 0, 365),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:    []string{"localhost"},
		IPAddresses: required,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, caCert, &key.PublicKey, caKey)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	if err := writePEM(serverCertPath, "CERTIFICATE", der, 0o644); err != nil {
		return err
	}
	return writePEM(serverKeyPath, "PRIVATE KEY", keyDER, 0o600)
}

func lanCertificateIPs() []net.IP {
	ips := []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}
	seen := map[string]bool{"127.0.0.1": true, "::1": true}
	for _, ip := range interfaceIPv4s() {
		text := ip.String()
		if ip != nil && !seen[text] {
			seen[text] = true
			ips = append(ips, ip)
		}
	}
	return ips
}

func certificateCovers(certificate *x509.Certificate, required []net.IP) bool {
	for _, ip := range required {
		found := false
		for _, existing := range certificate.IPAddresses {
			if existing.Equal(ip) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func loadOrCreateCA(certPath, keyPath string) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	if certPEM, err := os.ReadFile(certPath); err == nil {
		if keyPEM, keyErr := os.ReadFile(keyPath); keyErr == nil {
			if block, _ := pem.Decode(certPEM); block != nil {
				if certificate, parseErr := x509.ParseCertificate(block.Bytes); parseErr == nil && certificate.IsCA {
					if keyBlock, _ := pem.Decode(keyPEM); keyBlock != nil {
						if parsed, keyParseErr := x509.ParsePKCS8PrivateKey(keyBlock.Bytes); keyParseErr == nil {
							if key, ok := parsed.(*ecdsa.PrivateKey); ok {
								return certificate, key, nil
							}
						}
					}
				}
			}
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := randomSerial()
	if err != nil {
		return nil, nil, err
	}
	now := time.Now().UTC()
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "Teldrive Local CA",
			Organization: []string{"Teldrive"},
		},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(10, 0, 0),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	if err := writePEM(certPath, "CERTIFICATE", der, 0o644); err != nil {
		return nil, nil, err
	}
	if err := writePEM(keyPath, "PRIVATE KEY", keyDER, 0o600); err != nil {
		return nil, nil, err
	}
	return certificate, key, nil
}

func loadLeafCertificate(certPath, keyPath string) (*x509.Certificate, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(keyPath); err != nil {
		return nil, err
	}
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return nil, errors.New("invalid server certificate PEM")
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, err
	}
	if _, err := tls.LoadX509KeyPair(certPath, keyPath); err != nil {
		return nil, err
	}
	return certificate, nil
}

func randomSerial() (*big.Int, error) {
	return rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
}

func writePEM(path, kind string, der []byte, mode os.FileMode) error {
	encoded := pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der})
	if err := os.WriteFile(path, encoded, mode); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}
