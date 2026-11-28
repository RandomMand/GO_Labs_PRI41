package kripto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

// Как это работает:
//  1. Из секретного ключа (любой длины) делаем 32 байта через SHA-256 → это ключ AES-256.
//  2. Шифруем в режиме GCM: он не только скрывает данные, но и проверяет,
//     что их не подменили и что ключ правильный.
//  3. В начало результата кладём nonce (случайное число, 12 байт),
//     поэтому одна и та же строка каждый раз шифруется по-разному.
//  4. Результат кодируем в base64, чтобы его можно было скопировать как текст.

func sozdatGCM(klyuch string) (cipher.AEAD, error) {
	klyuch32 := sha256.Sum256([]byte(klyuch))
	blok, err := aes.NewCipher(klyuch32[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(blok)
}

// Zashifrovat шифрует текст ключом и возвращает base64-строку
func Zashifrovat(tekst, klyuch string) (string, error) {
	gcm, err := sozdatGCM(klyuch)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	shifr := gcm.Seal(nonce, nonce, []byte(tekst), nil) // nonce + зашифрованные данные
	return base64.StdEncoding.EncodeToString(shifr), nil
}

// Rasshifrovat расшифровывает base64-строку. При неверном ключе — ошибка.
func Rasshifrovat(shifrBase64, klyuch string) (string, error) {
	shifr, err := base64.StdEncoding.DecodeString(shifrBase64)
	if err != nil {
		return "", errors.New("строка не в формате base64")
	}
	gcm, err := sozdatGCM(klyuch)
	if err != nil {
		return "", err
	}
	if len(shifr) < gcm.NonceSize() {
		return "", errors.New("слишком короткие данные")
	}
	nonce, dannye := shifr[:gcm.NonceSize()], shifr[gcm.NonceSize():]
	tekst, err := gcm.Open(nil, nonce, dannye, nil)
	if err != nil {
		return "", errors.New("неверный ключ или данные повреждены")
	}
	return string(tekst), nil
}
