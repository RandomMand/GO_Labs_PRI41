package kripto

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

// Схема сертификатов:
//   ca.crt              — свой «удостоверяющий центр» (CA). Ему доверяют обе стороны.
//   server.crt/.key     — сертификат сервера, подписан CA (для localhost)
//   client.crt/.key     — сертификат клиента, подписан CA (для взаимной аутентификации)
// Клиент проверяет, что сертификат сервера подписан CA,
// сервер проверяет, что сертификат клиента подписан CA.

const PapkaSertifikatov = "certs"

func SertifikatyEst(papka string) bool {
	_, err := os.Stat(filepath.Join(papka, "client.key"))
	return err == nil
}

// SozdatSertifikaty создаёт CA, сертификат сервера и сертификат клиента
func SozdatSertifikaty(papka string) error {
	if err := os.MkdirAll(papka, 0700); err != nil {
		return err
	}
	srok := time.Now().AddDate(1, 0, 0) // действуют 1 год

	// 1. Удостоверяющий центр (подписывает сам себя)
	caKlyuch, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	caShablon := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Учебный CA"},
		NotBefore:             time.Now(),
		NotAfter:              srok,
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
	}
	caBaity, err := x509.CreateCertificate(rand.Reader, caShablon, caShablon, &caKlyuch.PublicKey, caKlyuch)
	if err != nil {
		return err
	}
	caSert, _ := x509.ParseCertificate(caBaity)
	if err := sohranitPEM(filepath.Join(papka, "ca.crt"), "CERTIFICATE", caBaity, 0644); err != nil {
		return err
	}

	// 2. Сервер: годится только для «серверной» роли и только для localhost
	serverShablon := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now(),
		NotAfter:     srok,
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if err := sozdatPodpisanny(papka, "server", serverShablon, caSert, caKlyuch); err != nil {
		return err
	}

	// 3. Клиент: годится только для «клиентской» роли
	klientShablon := &x509.Certificate{
		SerialNumber: big.NewInt(3),
		Subject:      pkix.Name{CommonName: "client"},
		NotBefore:    time.Now(),
		NotAfter:     srok,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	return sozdatPodpisanny(papka, "client", klientShablon, caSert, caKlyuch)
}

func sozdatPodpisanny(papka, imya string, shablon, caSert *x509.Certificate, caKlyuch *rsa.PrivateKey) error {
	klyuch, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	baity, err := x509.CreateCertificate(rand.Reader, shablon, caSert, &klyuch.PublicKey, caKlyuch)
	if err != nil {
		return err
	}
	if err := sohranitPEM(filepath.Join(papka, imya+".crt"), "CERTIFICATE", baity, 0644); err != nil {
		return err
	}
	return sohranitPEM(filepath.Join(papka, imya+".key"), "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(klyuch), 0600)
}

// ZagruzitCA — набор доверенных сертификатов (только наш CA)
func ZagruzitCA(papka string) (*x509.CertPool, error) {
	dannye, err := os.ReadFile(filepath.Join(papka, "ca.crt"))
	if err != nil {
		return nil, err
	}
	pul := x509.NewCertPool()
	if !pul.AppendCertsFromPEM(dannye) {
		return nil, errors.New("не удалось прочитать ca.crt")
	}
	return pul, nil
}

// ZagruzitParu — сертификат + закрытый ключ (imya = "server" или "client")
func ZagruzitParu(papka, imya string) (tls.Certificate, error) {
	return tls.LoadX509KeyPair(filepath.Join(papka, imya+".crt"), filepath.Join(papka, imya+".key"))
}
