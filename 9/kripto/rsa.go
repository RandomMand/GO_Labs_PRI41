package kripto

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
)

// Закрытый ключ — только у владельца, им ПОДПИСЫВАЮТ.
// Открытый ключ — можно раздавать всем, им ПРОВЕРЯЮТ подпись.
// Ключи хранятся в файлах формата PEM (обычный текст, можно открыть блокнотом).

const (
	FaylZakrytogo = "privat.pem"
	FaylOtkrytogo = "public.pem"
)

// SozdatKlyuchi создаёт пару RSA-2048 и сохраняет её в папку
func SozdatKlyuchi(papka string) error {
	zakryty, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(papka, 0700); err != nil {
		return err
	}
	otkrytyBaity, err := x509.MarshalPKIXPublicKey(&zakryty.PublicKey)
	if err != nil {
		return err
	}
	// 0600 — закрытый ключ может читать только владелец файла
	if err := sohranitPEM(filepath.Join(papka, FaylZakrytogo), "PRIVATE KEY", x509.MarshalPKCS1PrivateKey(zakryty), 0600); err != nil {
		return err
	}
	return sohranitPEM(filepath.Join(papka, FaylOtkrytogo), "PUBLIC KEY", otkrytyBaity, 0644)
}

func sohranitPEM(put, tip string, baity []byte, prava os.FileMode) error {
	return os.WriteFile(put, pem.EncodeToMemory(&pem.Block{Type: tip, Bytes: baity}), prava)
}

func prochitatPEM(put string) ([]byte, error) {
	dannye, err := os.ReadFile(put)
	if err != nil {
		return nil, err
	}
	blok, _ := pem.Decode(dannye)
	if blok == nil {
		return nil, errors.New("файл " + put + " не в формате PEM")
	}
	return blok.Bytes, nil
}

func ZagruzitZakrytyKlyuch(put string) (*rsa.PrivateKey, error) {
	baity, err := prochitatPEM(put)
	if err != nil {
		return nil, err
	}
	return x509.ParsePKCS1PrivateKey(baity)
}

func ZagruzitOtkrytyKlyuch(put string) (*rsa.PublicKey, error) {
	baity, err := prochitatPEM(put)
	if err != nil {
		return nil, err
	}
	klyuch, err := x509.ParsePKIXPublicKey(baity)
	if err != nil {
		return nil, err
	}
	rsaKlyuch, ok := klyuch.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("это не RSA-ключ")
	}
	return rsaKlyuch, nil
}

// Podpisat: считаем SHA-256 сообщения и подписываем хэш закрытым ключом (RSA-PSS)
func Podpisat(soobshenie string, klyuch *rsa.PrivateKey) (string, error) {
	hesh := sha256.Sum256([]byte(soobshenie))
	podpis, err := rsa.SignPSS(rand.Reader, klyuch, crypto.SHA256, hesh[:], nil)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(podpis), nil
}

// ProveritPodpis: true, если подпись сделана закрытым ключом этой пары
// и сообщение не менялось после подписи
func ProveritPodpis(soobshenie, podpisBase64 string, klyuch *rsa.PublicKey) bool {
	podpis, err := base64.StdEncoding.DecodeString(podpisBase64)
	if err != nil {
		return false
	}
	hesh := sha256.Sum256([]byte(soobshenie))
	return rsa.VerifyPSS(klyuch, crypto.SHA256, hesh[:], podpis, nil) == nil
}
