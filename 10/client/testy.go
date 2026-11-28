package main

// ТЕСТЫ
//   testNeskolkihKlientov — несколько клиентов одновременно (с разными ролями)
//   avtoTest              — проверка всех заданий: хэши, AES, RSA, TLS, JWT, роли, CSRF, сессии

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"crud/kripto"
)

// 5 клиентов в отдельных горутинах. Нечётные — admin (добавляют и удаляют),
// чётные — user (только читают, попытка удаления должна дать 403).
func testNeskolkihKlientov() {
	const kolichestvo = 5
	fmt.Println("Запуск", kolichestvo, "клиентов одновременно...")
	nachalo := time.Now()

	var gruppa sync.WaitGroup
	var mu sync.Mutex
	uspeshnyh := 0

	for nomer := 1; nomer <= kolichestvo; nomer++ {
		gruppa.Add(1)
		go func(nomer int) {
			defer gruppa.Done()
			k := NovyKlient(fmt.Sprintf("Клиент-%d", nomer))
			etoAdmin := nomer%2 == 1

			var err error
			if etoAdmin {
				err = k.Voyti("admin", "admin123")
			} else {
				err = k.Voyti("user", "user123")
			}
			if err != nil {
				fmt.Printf("[%s] ошибка входа: %v\n", k.imya, err)
				return
			}
			fmt.Printf("[%s] вошёл с ролью %s\n", k.imya, k.rol)

			if etoAdmin {
				novy, err := k.Dobavit(Polzovatel{
					Imya: fmt.Sprintf("Тестовый-%d", nomer), Email: fmt.Sprintf("test%d@mail.ru", nomer), Vozrast: 20 + nomer,
				})
				if err != nil {
					fmt.Printf("[%s] ошибка добавления: %v\n", k.imya, err)
					return
				}
				fmt.Printf("[%s] добавил пользователя ID=%d\n", k.imya, novy.ID)
				if err := k.Udalit(novy.ID); err != nil {
					fmt.Printf("[%s] ошибка удаления: %v\n", k.imya, err)
					return
				}
				fmt.Printf("[%s] удалил ID=%d\n", k.imya, novy.ID)
			} else {
				spisok, err := k.PoluchitVseh()
				if err != nil {
					fmt.Printf("[%s] ошибка чтения: %v\n", k.imya, err)
					return
				}
				fmt.Printf("[%s] видит %d пользователей\n", k.imya, len(spisok))
				err = k.Udalit(1)
				if !kodOshibki(err, 403) {
					fmt.Printf("[%s] ожидался отказ 403, получено: %v\n", k.imya, err)
					return
				}
				fmt.Printf("[%s] попытка удаления отклонена (403) — роль user\n", k.imya)
			}
			k.Vyyti()

			mu.Lock()
			uspeshnyh++
			mu.Unlock()
		}(nomer)
	}
	gruppa.Wait()
	fmt.Printf("Готово: успешно %d из %d клиентов за %v\n", uspeshnyh, kolichestvo, time.Since(nachalo))
}

// true, если сервер вернул ошибку с нужным кодом
func kodOshibki(err error, kod int) bool {
	var o *OshibkaServera
	return errors.As(err, &o) && o.Kod == kod
}

func avtoTest() {
	uspeshno, vsego := 0, 0
	proverka := func(nazvanie string, ok bool) {
		vsego++
		if ok {
			uspeshno++
			fmt.Println("  ✅", nazvanie)
		} else {
			fmt.Println("  ❌", nazvanie)
		}
	}

	// ---------- Задание 1 ----------
	fmt.Println("1. Хэширование:")
	h, _ := kripto.Heshirovat("SHA-256", "abc")
	proverka("SHA-256(\"abc\") совпадает с эталоном", h == "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad")
	h, _ = kripto.Heshirovat("MD5", "abc")
	proverka("MD5(\"abc\") совпадает с эталоном", h == "900150983cd24fb0d6963f7d28e17f72")
	h, _ = kripto.Heshirovat("SHA-512", "abc")
	proverka("SHA-512 даёт 128 символов", len(h) == 128)
	_, ok, _ := kripto.ProveritCelostnost("abc", h)
	proverka("Целостность: верная строка + её хэш → совпадает", ok)
	_, ok, _ = kripto.ProveritCelostnost("abd", h)
	proverka("Целостность: изменённая строка → не совпадает", !ok)

	// ---------- Задание 2 ----------
	fmt.Println("2. AES:")
	shifr1, err1 := kripto.Zashifrovat("секретные данные", "ключ123")
	shifr2, _ := kripto.Zashifrovat("секретные данные", "ключ123")
	tekst, err2 := kripto.Rasshifrovat(shifr1, "ключ123")
	proverka("Зашифровать и расшифровать тем же ключом", err1 == nil && err2 == nil && tekst == "секретные данные")
	_, err := kripto.Rasshifrovat(shifr1, "другой ключ")
	proverka("Расшифровка чужим ключом → ошибка", err != nil)
	proverka("Одна строка шифруется каждый раз по-разному", shifr1 != shifr2)

	// ---------- Задание 3 ----------
	fmt.Println("3. RSA и цифровая подпись:")
	vremennaya, _ := os.MkdirTemp("", "klyuchi") // чтобы не затереть ваши ключи в keys/
	defer os.RemoveAll(vremennaya)
	err = kripto.SozdatKlyuchi(vremennaya)
	_, errFayl := os.Stat(filepath.Join(vremennaya, kripto.FaylOtkrytogo))
	proverka("Пара ключей создана и сохранена в файлы", err == nil && errFayl == nil)
	zakryty, _ := kripto.ZagruzitZakrytyKlyuch(filepath.Join(vremennaya, kripto.FaylZakrytogo))
	otkryty, _ := kripto.ZagruzitOtkrytyKlyuch(filepath.Join(vremennaya, kripto.FaylOtkrytogo))
	podpis, _ := kripto.Podpisat("сообщение", zakryty)
	proverka("Подпись проверяется открытым ключом", kripto.ProveritPodpis("сообщение", podpis, otkryty))
	proverka("Изменённое сообщение → подпись неверна", !kripto.ProveritPodpis("сообщениЕ", podpis, otkryty))

	// ---------- Задание 4 ----------
	fmt.Println("4. TLS-канал:")
	konfig, _ := konfigTLS(true, true)
	otvet, _, err := otpravitPoTLS(konfig, "тест")
	proverka("Взаимная аутентификация: обмен сообщениями", err == nil && strings.Contains(otvet, "тест"))
	konfig, _ = konfigTLS(false, true)
	_, _, err = otpravitPoTLS(konfig, "тест")
	proverka("Клиент без сертификата → сервер отказывает", err != nil)
	konfig, _ = konfigTLS(true, false)
	_, _, err = otpravitPoTLS(konfig, "тест")
	proverka("Клиент не доверяет сертификату сервера → не подключается", err != nil)

	// ---------- Задание 5 ----------
	fmt.Println("5. JWT и роли:")
	k := NovyKlient("Тестер")
	_, err = k.PoluchitVseh()
	proverka("Без токена → 401", kodOshibki(err, 401))
	proverka("Неверный пароль → 401", kodOshibki(k.Voyti("admin", "nepravilny"), 401))

	k.token = "musor.musor.musor"
	_, err = k.PoluchitVseh()
	proverka("Невалидный токен → 401", kodOshibki(err, 401))

	polzovatel := NovyKlient("user")
	err = polzovatel.Voyti("user", "user123")
	proverka("Вход user → JWT получен", err == nil && strings.Count(polzovatel.token, ".") == 2)
	_, err = polzovatel.PoluchitVseh()
	proverka("user: GET /users → разрешено", err == nil)
	_, err = polzovatel.Dobavit(Polzovatel{Imya: "X", Email: "x@x.ru", Vozrast: 1})
	proverka("user: POST /users → 403 (нет прав)", kodOshibki(err, 403))
	proverka("user: DELETE /users/1 → 403 (нет прав)", kodOshibki(polzovatel.Udalit(1), 403))

	// Подделка: меняем в токене роль user на admin, подпись оставляем старую
	chasti := strings.Split(polzovatel.token, ".")
	dannye, _ := base64.RawURLEncoding.DecodeString(chasti[1])
	poddelka := strings.Replace(string(dannye), `"role":"user"`, `"role":"admin"`, 1)
	k.token = chasti[0] + "." + base64.RawURLEncoding.EncodeToString([]byte(poddelka)) + "." + chasti[2]
	err = k.Udalit(1)
	proverka("Токен с подделанной ролью admin → 401", kodOshibki(err, 401))
	polzovatel.Vyyti()

	k = NovyKlient("admin")
	proverka("Вход admin", k.Voyti("admin", "admin123") == nil)
	info, _ := k.KtoYa()
	proverka("GET /me → роль admin, вход через JWT", info["rol"] == "admin" && info["sposob"] == "JWT")
	novy, err := k.Dobavit(Polzovatel{Imya: "Автотест", Email: "auto@test.ru", Vozrast: 30})
	proverka("admin: POST /users → создан", err == nil && novy.ID > 0)
	p, err := k.PoluchitOdnogo(novy.ID)
	proverka("admin: GET /users/{id} → данные совпадают", err == nil && p.Imya == "Автотест")
	p.Vozrast = 31
	obnovlenny, err := k.Obnovit(novy.ID, p)
	proverka("admin: PUT /users/{id} → обновлён", err == nil && obnovlenny.Vozrast == 31)
	proverka("admin: DELETE /users/{id} → удалён", k.Udalit(novy.ID) == nil)
	_, err = k.PoluchitOdnogo(novy.ID)
	proverka("GET удалённого → 404", kodOshibki(err, 404))
	proverka("Битый JSON → 400", kodOshibki(k.otpravitZapros("POST", "/users", "{не json", nil), 400))
	_, err = k.Dobavit(Polzovatel{Imya: "", Email: "x@x.ru"})
	proverka("Пустое имя → 400", kodOshibki(err, 400))
	proverka("GET /users/abc → 400", kodOshibki(k.otpravitZapros("GET", "/users/abc", nil, nil), 400))
	proverka("Неизвестный маршрут → 404", kodOshibki(k.otpravitZapros("GET", "/neizvestno", nil, nil), 404))

	// ---------- Задание 6 ----------
	fmt.Println("6. Сессии и CSRF:")
	b := NovyKlient("браузер")
	b.rezhimCookie = true // работаем как браузер: только cookie, без JWT
	proverka("Вход → cookie сессии и CSRF-токен получены", b.Voyti("admin", "admin123") == nil && b.csrf != "")
	info, err = b.KtoYa()
	proverka("GET /me по cookie → сессия найдена", err == nil && info["sposob"] == "cookie")

	nastoyashiyCSRF := b.csrf
	b.csrf = "" // имитация CSRF-атаки: чужой сайт отправляет запрос с cookie, но токена не знает
	_, err = b.Dobavit(Polzovatel{Imya: "Хакер", Email: "h@h.ru", Vozrast: 1})
	proverka("POST по cookie без CSRF-токена → 403 (атака отбита)", kodOshibki(err, 403))
	b.csrf = "poddelny-token"
	_, err = b.Dobavit(Polzovatel{Imya: "Хакер", Email: "h@h.ru", Vozrast: 1})
	proverka("POST по cookie с неверным CSRF-токеном → 403", kodOshibki(err, 403))
	b.csrf = nastoyashiyCSRF
	novy, err = b.Dobavit(Polzovatel{Imya: "Через cookie", Email: "c@c.ru", Vozrast: 5})
	proverka("POST по cookie с верным CSRF-токеном → создан", err == nil)
	proverka("DELETE по cookie с верным CSRF-токеном → удалён", b.Udalit(novy.ID) == nil)
	proverka("POST /logout → сессия завершена", b.Vyyti() == nil)
	_, err = b.PoluchitVseh()
	proverka("После выхода cookie не работает → 401", kodOshibki(err, 401))

	staryJWT := k.token
	k.Vyyti()
	k.token = staryJWT
	_, err = k.PoluchitVseh()
	proverka("После выхода старый JWT не работает → 401", kodOshibki(err, 401))

	fmt.Printf("\nИтог: пройдено %d из %d проверок\n", uspeshno, vsego)
}
