package kripto

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// JWT — это три части через точку:  ЗАГОЛОВОК.ДАННЫЕ.ПОДПИСЬ
//   заголовок — {"alg":"HS256","typ":"JWT"} в base64url
//   данные    — кто это, какая роль, до какого времени действует (base64url)
//   подпись   — HMAC-SHA256 от «заголовок.данные» секретным ключом сервера
// Данные НЕ зашифрованы (их может прочитать кто угодно), но подделать их нельзя:
// при любом изменении подпись перестанет совпадать.

type Zayavki struct {
	Login    string `json:"sub"`  // кому выдан
	Rol      string `json:"role"` // admin или user
	Sessiya  string `json:"sid"`  // id сессии на сервере (для выхода из системы)
	Istekaet int64  `json:"exp"`  // время окончания (Unix-секунды)
}

var zagolovokJWT = base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))

func podpisatHMAC(tekst string, sekret []byte) string {
	mac := hmac.New(sha256.New, sekret)
	mac.Write([]byte(tekst))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func SozdatJWT(z Zayavki, sekret []byte) (string, error) {
	dannye, err := json.Marshal(z)
	if err != nil {
		return "", err
	}
	nachalo := zagolovokJWT + "." + base64.RawURLEncoding.EncodeToString(dannye)
	return nachalo + "." + podpisatHMAC(nachalo, sekret), nil
}

// ProveritJWT проверяет подпись и срок действия.
// Алгоритм из заголовка намеренно не читаем — всегда HS256,
// так атакующий не сможет подсунуть токен с "alg":"none".
func ProveritJWT(token string, sekret []byte) (Zayavki, error) {
	var z Zayavki
	chasti := strings.Split(token, ".")
	if len(chasti) != 3 {
		return z, errors.New("неверный формат токена")
	}
	ozhidaemaya := podpisatHMAC(chasti[0]+"."+chasti[1], sekret)
	if !hmac.Equal([]byte(ozhidaemaya), []byte(chasti[2])) {
		return z, errors.New("неверная подпись токена")
	}
	dannye, err := base64.RawURLEncoding.DecodeString(chasti[1])
	if err != nil || json.Unmarshal(dannye, &z) != nil {
		return z, errors.New("не удалось прочитать данные токена")
	}
	if time.Now().Unix() > z.Istekaet {
		return z, errors.New("срок действия токена истёк")
	}
	return z, nil
}
