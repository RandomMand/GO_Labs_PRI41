package main

// АВТОРИЗАЦИЯ (задания 5 и 6)
//
// После входа сервер:
//   1. создаёт СЕССИЮ (хранится на сервере, живёт 30 минут);
//   2. выдаёт JWT, внутри которого записан id сессии и роль;
//   3. ставит cookie session_id (HttpOnly — недоступна JavaScript,
//      Secure — только по HTTPS, SameSite=Strict — не отправляется с чужих сайтов);
//   4. выдаёт CSRF-токен — случайную строку, привязанную к сессии.
//
// Клиент может подтверждать вход двумя способами:
//   а) заголовок "Authorization: Bearer <JWT>" — так работают программы;
//   б) cookie session_id — так работает браузер.
// CSRF-атака возможна только при способе (б): браузер сам прикладывает cookie
// к запросу с чужого сайта. Поэтому для (б) все изменяющие запросы
// (POST/PUT/DELETE) обязаны содержать заголовок X-CSRF-Token.
// Чужой сайт этот токен не знает — запрос будет отклонён (403).
//
// Выход (logout) удаляет сессию — после этого не работают ни cookie, ни JWT.

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"crud/kripto"
)

const (
	rolAdmin      = "admin"
	rolUser       = "user"
	lyuboyRol     = "" // любой вошедший пользователь
	vremyaZhizni  = 30 * time.Minute
	imyaCookie    = "session_id"
	zagolovokCSRF = "X-CSRF-Token"
)

type Sessiya struct {
	Login    string
	Rol      string
	CSRF     string
	Istekaet time.Time
}

// Учётные записи. Пароли хранятся не открытым текстом, а в виде хэша SHA-256
// с «солью» (задание 1). В реальном проекте лучше bcrypt или argon2.
type UchetnayaZapis struct {
	HeshParolya string
	Rol         string
}

const sol = "uchebnaya-sol-"

func heshParolya(parol string) string {
	h, _ := kripto.Heshirovat("SHA-256", sol+parol)
	return h
}

var uchetnyeZapisi = map[string]UchetnayaZapis{
	"admin": {HeshParolya: heshParolya("admin123"), Rol: rolAdmin},
	"user":  {HeshParolya: heshParolya("user123"), Rol: rolUser},
}

func sluchaynayaStroka() string {
	baity := make([]byte, 16)
	rand.Read(baity)
	return hex.EncodeToString(baity)
}

// Сравнение секретов за одинаковое время (защита от атак по времени ответа)
func ravnyBezopasno(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// ===================== ВХОД / ВЫХОД =====================

// POST /login  {"login":"admin","parol":"admin123"}
func (s *Server) obrabotchikLogin(w http.ResponseWriter, r *http.Request) {
	var vhod struct {
		Login string `json:"login"`
		Parol string `json:"parol"`
	}
	if err := json.NewDecoder(r.Body).Decode(&vhod); err != nil {
		otvetitOshibkoy(w, http.StatusBadRequest, "неверный формат JSON")
		return
	}
	zapis, est := uchetnyeZapisi[vhod.Login]
	if !est || !ravnyBezopasno(zapis.HeshParolya, heshParolya(vhod.Parol)) {
		otvetitOshibkoy(w, http.StatusUnauthorized, "неверный логин или пароль")
		return
	}

	// 1. Сессия
	idSessii := sluchaynayaStroka()
	sessiya := &Sessiya{
		Login:    vhod.Login,
		Rol:      zapis.Rol,
		CSRF:     sluchaynayaStroka(),
		Istekaet: time.Now().Add(vremyaZhizni),
	}
	s.mu.Lock()
	s.sessii[idSessii] = sessiya
	s.mu.Unlock()

	// 2. JWT
	token, err := kripto.SozdatJWT(kripto.Zayavki{
		Login: vhod.Login, Rol: zapis.Rol, Sessiya: idSessii, Istekaet: sessiya.Istekaet.Unix(),
	}, s.sekretJWT)
	if err != nil {
		otvetitOshibkoy(w, http.StatusInternalServerError, "не удалось создать токен")
		return
	}

	// 3. Cookie
	http.SetCookie(w, &http.Cookie{
		Name:     imyaCookie,
		Value:    idSessii,
		Path:     "/",
		Expires:  sessiya.Istekaet,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})

	fmt.Printf("Сервер: вошёл %s (роль %s)\n", vhod.Login, zapis.Rol)
	otvetitJSON(w, http.StatusOK, map[string]string{
		"token":      token,
		"csrf_token": sessiya.CSRF, // 4. CSRF-токен
		"login":      vhod.Login,
		"rol":        zapis.Rol,
	})
}

// POST /logout — удаляет сессию на сервере и cookie у клиента
func (s *Server) obrabotchikLogout(w http.ResponseWriter, r *http.Request) {
	idSessii, _, _, _ := s.naytiSessiyu(r)
	s.mu.Lock()
	delete(s.sessii, idSessii)
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: imyaCookie, Value: "", Path: "/", MaxAge: -1})
	otvetitJSON(w, http.StatusOK, map[string]string{"status": "сессия завершена"})
}

// GET /me — информация о текущей сессии
func (s *Server) obrabotchikMe(w http.ResponseWriter, r *http.Request) {
	_, sessiya, sposob, _ := s.naytiSessiyu(r)
	otvetitJSON(w, http.StatusOK, map[string]string{
		"login":    sessiya.Login,
		"rol":      sessiya.Rol,
		"sposob":   sposob,
		"istekaet": sessiya.Istekaet.Format("15:04:05"),
	})
}

// ===================== ПРОВЕРКА ДОСТУПА =====================

// naytiSessiyu определяет, кто прислал запрос.
// Возвращает id сессии, сессию, способ ("JWT" или "cookie") и текст ошибки.
func (s *Server) naytiSessiyu(r *http.Request) (string, Sessiya, string, string) {
	var idSessii, sposob string

	if zagolovok := r.Header.Get("Authorization"); strings.HasPrefix(zagolovok, "Bearer ") {
		zayavki, err := kripto.ProveritJWT(strings.TrimPrefix(zagolovok, "Bearer "), s.sekretJWT)
		if err != nil {
			return "", Sessiya{}, "", err.Error()
		}
		idSessii, sposob = zayavki.Sessiya, "JWT"
	} else if cookie, err := r.Cookie(imyaCookie); err == nil {
		idSessii, sposob = cookie.Value, "cookie"
	} else {
		return "", Sessiya{}, "", "требуется авторизация"
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	sessiya, est := s.sessii[idSessii]
	if !est {
		return "", Sessiya{}, "", "сессия не найдена или завершена"
	}
	if time.Now().After(sessiya.Istekaet) {
		delete(s.sessii, idSessii)
		return "", Sessiya{}, "", "сессия истекла, войдите снова"
	}
	return idSessii, *sessiya, sposob, ""
}

// dostup — middleware. Пропускает запрос, только если:
//  1. пользователь вошёл (JWT или cookie)              иначе 401
//  2. при входе по cookie есть верный CSRF-токен        иначе 403
//  3. у пользователя нужная роль                         иначе 403
func (s *Server) dostup(nuzhnayaRol string, sleduyushiy http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, sessiya, sposob, oshibka := s.naytiSessiyu(r)
		if oshibka != "" {
			otvetitOshibkoy(w, http.StatusUnauthorized, oshibka)
			return
		}
		if sposob == "cookie" && r.Method != http.MethodGet {
			if !ravnyBezopasno(r.Header.Get(zagolovokCSRF), sessiya.CSRF) {
				fmt.Println("Сервер: отклонён запрос без верного CSRF-токена (возможная CSRF-атака)")
				otvetitOshibkoy(w, http.StatusForbidden, "CSRF-токен отсутствует или неверен")
				return
			}
		}
		if nuzhnayaRol != lyuboyRol && sessiya.Rol != nuzhnayaRol {
			otvetitOshibkoy(w, http.StatusForbidden, "недостаточно прав: нужна роль "+nuzhnayaRol)
			return
		}
		sleduyushiy(w, r)
	}
}
