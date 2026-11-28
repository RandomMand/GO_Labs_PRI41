// Пакет kripto — общие криптографические функции.
// Им пользуются и сервер, и клиент.
//
//	hesh.go        — задание 1: хэширование и проверка целостности
//	aes.go         — задание 2: симметричное шифрование AES
//	rsa.go         — задание 3: ключи RSA и цифровая подпись
//	sertifikaty.go — задание 4: сертификаты для TLS
//	jwt.go         — задание 5: JWT-токены
package kripto

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"hash"
	"strings"
)

// Поддерживаемые алгоритмы. MD5 и SHA-1 считаются устаревшими
// (для них найдены коллизии), оставлены для сравнения.
var Algoritmy = []string{"MD5", "SHA-1", "SHA-256", "SHA-512"}

func novyHesh(algoritm string) (hash.Hash, error) {
	switch algoritm {
	case "MD5":
		return md5.New(), nil
	case "SHA-1":
		return sha1.New(), nil
	case "SHA-256":
		return sha256.New(), nil
	case "SHA-512":
		return sha512.New(), nil
	}
	return nil, fmt.Errorf("неизвестный алгоритм: %s", algoritm)
}

// Heshirovat возвращает хэш строки в шестнадцатеричном виде
func Heshirovat(algoritm, dannye string) (string, error) {
	h, err := novyHesh(algoritm)
	if err != nil {
		return "", err
	}
	h.Write([]byte(dannye))
	return hex.EncodeToString(h.Sum(nil)), nil
}

// OpredelitAlgoritm угадывает алгоритм по длине хэша
func OpredelitAlgoritm(hesh string) (string, error) {
	switch len(strings.TrimSpace(hesh)) {
	case 32:
		return "MD5", nil
	case 40:
		return "SHA-1", nil
	case 64:
		return "SHA-256", nil
	case 128:
		return "SHA-512", nil
	}
	return "", fmt.Errorf("не удалось определить алгоритм по длине хэша (%d символов)", len(hesh))
}

// ProveritCelostnost: совпадает ли хэш строки с переданным хэшем.
// Алгоритм определяется автоматически по длине хэша.
func ProveritCelostnost(dannye, hesh string) (algoritm string, sovpadaet bool, err error) {
	algoritm, err = OpredelitAlgoritm(hesh)
	if err != nil {
		return "", false, err
	}
	vychislenny, _ := Heshirovat(algoritm, dannye)
	return algoritm, strings.EqualFold(vychislenny, strings.TrimSpace(hesh)), nil
}
