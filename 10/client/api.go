package main

// РАБОТА С REST API (прошлая работа + задания 5 и 6)
// Все запросы идут через ОДНУ функцию otpravitZapros.
// Клиент умеет подтверждать вход двумя способами:
//   режим JWT    — заголовок Authorization: Bearer <токен>
//   режим cookie — cookie session_id (как браузер) + заголовок X-CSRF-Token

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strconv"
	"strings"
	"time"
)

const adresAPI = "https://localhost:8443"

type Polzovatel struct {
	ID      int    `json:"id"`
	Imya    string `json:"imya"`
	Email   string `json:"email"`
	Vozrast int    `json:"vozrast"`
}

type OshibkaServera struct {
	Kod   int
	Tekst string
}

func (o *OshibkaServera) Error() string {
	return fmt.Sprintf("ошибка %d: %s", o.Kod, o.Tekst)
}

type Klient struct {
	imya         string
	rol          string
	token        string // JWT, сохраняется после входа
	csrf         string // CSRF-токен, сохраняется после входа
	rezhimCookie bool   // false — JWT в заголовке, true — cookie + CSRF
	http         *http.Client
}

// pulCA — сертификат нашего CA. Загружается в main().
// По нему клиент проверяет, что подключился к настоящему серверу.
var pulCA *x509.CertPool

func NovyKlient(imya string) *Klient {
	banka, _ := cookiejar.New(nil) // хранилище cookie, как в браузере
	return &Klient{
		imya: imya,
		http: &http.Client{
			Timeout:   5 * time.Second,
			Jar:       banka,
			Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pulCA}},
		},
	}
}

// otpravitZapros — общая функция для ВСЕХ запросов к API.
//
//	telo     — структура (станет JSON) или строка (отправится как есть)
//	rezultat — куда положить ответ (может быть nil)
func (k *Klient) otpravitZapros(metod, put string, telo interface{}, rezultat interface{}) error {
	var dannye io.Reader
	if stroka, etoStroka := telo.(string); etoStroka {
		dannye = strings.NewReader(stroka)
	} else if telo != nil {
		baity, err := json.Marshal(telo)
		if err != nil {
			return err
		}
		dannye = bytes.NewReader(baity)
	}

	zapros, err := http.NewRequest(metod, adresAPI+put, dannye)
	if err != nil {
		return err
	}
	zapros.Header.Set("Content-Type", "application/json")
	if k.rezhimCookie {
		// cookie браузер (cookiejar) подставит сам, нужно добавить только CSRF-токен
		if metod != "GET" && k.csrf != "" {
			zapros.Header.Set("X-CSRF-Token", k.csrf)
		}
	} else if k.token != "" {
		zapros.Header.Set("Authorization", "Bearer "+k.token)
	}

	otvet, err := k.http.Do(zapros)
	if err != nil {
		return fmt.Errorf("не удалось подключиться (запущен ли сервер?): %v", err)
	}
	defer otvet.Body.Close()
	baity, _ := io.ReadAll(otvet.Body)

	if otvet.StatusCode >= 400 {
		var o struct {
			Oshibka string `json:"oshibka"`
		}
		json.Unmarshal(baity, &o)
		if o.Oshibka == "" {
			o.Oshibka = strings.TrimSpace(string(baity))
		}
		return &OshibkaServera{Kod: otvet.StatusCode, Tekst: o.Oshibka}
	}
	if rezultat != nil {
		if err := json.Unmarshal(baity, rezultat); err != nil {
			return fmt.Errorf("не удалось разобрать ответ сервера: %v", err)
		}
	}
	return nil
}

// ===================== ОПЕРАЦИИ =====================

func (k *Klient) Voyti(login, parol string) error {
	var otvet struct {
		Token string `json:"token"`
		CSRF  string `json:"csrf_token"`
		Rol   string `json:"rol"`
	}
	err := k.otpravitZapros("POST", "/login", map[string]string{"login": login, "parol": parol}, &otvet)
	if err != nil {
		return err
	}
	k.token, k.csrf, k.rol = otvet.Token, otvet.CSRF, otvet.Rol
	return nil
}

func (k *Klient) Vyyti() error {
	err := k.otpravitZapros("POST", "/logout", nil, nil)
	k.token, k.csrf, k.rol = "", "", ""
	return err
}

func (k *Klient) KtoYa() (map[string]string, error) {
	var info map[string]string
	err := k.otpravitZapros("GET", "/me", nil, &info)
	return info, err
}

func (k *Klient) PoluchitVseh() ([]Polzovatel, error) {
	var spisok []Polzovatel
	err := k.otpravitZapros("GET", "/users", nil, &spisok)
	return spisok, err
}

func (k *Klient) PoluchitOdnogo(id int) (Polzovatel, error) {
	var p Polzovatel
	err := k.otpravitZapros("GET", "/users/"+strconv.Itoa(id), nil, &p)
	return p, err
}

func (k *Klient) Dobavit(p Polzovatel) (Polzovatel, error) {
	var novy Polzovatel
	err := k.otpravitZapros("POST", "/users", p, &novy)
	return novy, err
}

func (k *Klient) Obnovit(id int, p Polzovatel) (Polzovatel, error) {
	var obnovlenny Polzovatel
	err := k.otpravitZapros("PUT", "/users/"+strconv.Itoa(id), p, &obnovlenny)
	return obnovlenny, err
}

func (k *Klient) Udalit(id int) error {
	return k.otpravitZapros("DELETE", "/users/"+strconv.Itoa(id), nil, nil)
}

// ===================== ВЫВОД НА ЭКРАН =====================

func pokazatTablicu(spisok []Polzovatel) {
	if len(spisok) == 0 {
		fmt.Println("Список пользователей пуст")
		return
	}
	fmt.Printf("%-4s | %-15s | %-25s | %s\n", "ID", "Имя", "Email", "Возраст")
	fmt.Println(strings.Repeat("-", 60))
	for _, p := range spisok {
		fmt.Printf("%-4d | %-15s | %-25s | %d\n", p.ID, p.Imya, p.Email, p.Vozrast)
	}
	fmt.Println("Всего:", len(spisok))
}

func pokazatPolzovatelya(p Polzovatel) {
	fmt.Println("  ID:     ", p.ID)
	fmt.Println("  Имя:    ", p.Imya)
	fmt.Println("  Email:  ", p.Email)
	fmt.Println("  Возраст:", p.Vozrast)
}

func pokazatOshibku(err error) {
	var o *OshibkaServera
	if !errors.As(err, &o) {
		fmt.Println("❌ Ошибка:", err)
		return
	}
	poyasnenie := map[int]string{
		400: "неверные данные",
		401: "нужно войти (пункт 1)",
		403: "доступ запрещён",
		404: "не найдено",
		405: "метод не поддерживается",
		500: "ошибка на сервере",
	}[o.Kod]
	fmt.Printf("❌ Сервер ответил %d (%s): %s\n", o.Kod, poyasnenie, o.Tekst)
}

// ===================== ПУНКТЫ МЕНЮ =====================

func punktVoyti(k *Klient) {
	login := prochitatStroku("Логин: ")
	parol := prochitatStroku("Пароль: ")
	if err := k.Voyti(login, parol); err != nil {
		pokazatOshibku(err)
		return
	}
	k.imya = login
	fmt.Println("✅ Вход выполнен, роль:", k.rol)
	fmt.Println("   JWT сохранён:       ", k.token[:30]+"...")
	fmt.Println("   CSRF-токен сохранён:", k.csrf[:8]+"...")
}

func punktKtoYa(k *Klient) {
	info, err := k.KtoYa()
	if err != nil {
		pokazatOshibku(err)
		return
	}
	fmt.Printf("Сессия: %s, роль %s, вход подтверждён через %s, истекает в %s\n",
		info["login"], info["rol"], info["sposob"], info["istekaet"])
}

func punktPokazatVseh(k *Klient) {
	spisok, err := k.PoluchitVseh()
	if err != nil {
		pokazatOshibku(err)
		return
	}
	pokazatTablicu(spisok)
}

func punktNayti(k *Klient) {
	id, ok := prochitatChislo("ID пользователя: ")
	if !ok {
		return
	}
	p, err := k.PoluchitOdnogo(id)
	if err != nil {
		pokazatOshibku(err)
		return
	}
	pokazatPolzovatelya(p)
}

func punktDobavit(k *Klient) {
	var p Polzovatel
	p.Imya = prochitatStroku("Имя: ")
	p.Email = prochitatStroku("Email: ")
	vozrast, ok := prochitatChislo("Возраст: ")
	if !ok {
		return
	}
	p.Vozrast = vozrast
	novy, err := k.Dobavit(p)
	if err != nil {
		pokazatOshibku(err)
		return
	}
	fmt.Println("✅ Пользователь добавлен:")
	pokazatPolzovatelya(novy)
}

func punktObnovit(k *Klient) {
	id, ok := prochitatChislo("ID пользователя: ")
	if !ok {
		return
	}
	p, err := k.PoluchitOdnogo(id)
	if err != nil {
		pokazatOshibku(err)
		return
	}
	fmt.Println("Нажмите Enter, чтобы оставить значение без изменений")
	if s := prochitatStroku("Имя [" + p.Imya + "]: "); s != "" {
		p.Imya = s
	}
	if s := prochitatStroku("Email [" + p.Email + "]: "); s != "" {
		p.Email = s
	}
	if s := prochitatStroku("Возраст [" + strconv.Itoa(p.Vozrast) + "]: "); s != "" {
		vozrast, err := strconv.Atoi(s)
		if err != nil {
			fmt.Println("❌ Возраст должен быть числом")
			return
		}
		p.Vozrast = vozrast
	}
	obnovlenny, err := k.Obnovit(id, p)
	if err != nil {
		pokazatOshibku(err)
		return
	}
	fmt.Println("✅ Пользователь обновлён:")
	pokazatPolzovatelya(obnovlenny)
}

func punktUdalit(k *Klient) {
	id, ok := prochitatChislo("ID пользователя: ")
	if !ok {
		return
	}
	if prochitatStroku("Точно удалить? (да/нет): ") != "да" {
		fmt.Println("Удаление отменено")
		return
	}
	if err := k.Udalit(id); err != nil {
		pokazatOshibku(err)
		return
	}
	fmt.Println("✅ Пользователь удалён")
}

func punktVyyti(k *Klient) {
	if k.token == "" {
		fmt.Println("Вы и так не вошли")
		return
	}
	if err := k.Vyyti(); err != nil {
		pokazatOshibku(err)
		return
	}
	k.imya = ""
	fmt.Println("✅ Сессия завершена, токены удалены")
}

func punktRezhim(k *Klient) {
	k.rezhimCookie = !k.rezhimCookie
	if k.rezhimCookie {
		fmt.Println("Режим: cookie-сессия + CSRF-токен (как браузер)")
	} else {
		fmt.Println("Режим: JWT в заголовке Authorization")
	}
}
