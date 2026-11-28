package main

// КЛИЕНТ. Файлы:
//   main.go          — меню и ввод с клавиатуры (этот файл)
//   api.go           — запросы к REST API: CRUD, JWT, cookie-сессия + CSRF (задания 5, 6)
//   kriptografiya.go — хэши, AES, RSA-подпись (задания 1, 2, 3)
//   tls_kanal.go     — TCP через TLS со взаимной аутентификацией (задание 4)
//   testy.go         — несколько клиентов одновременно и автотест всего

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"crud/kripto"
)

var vvod = bufio.NewReader(os.Stdin)

func prochitatStroku(podskazka string) string {
	fmt.Print(podskazka)
	stroka, _ := vvod.ReadString('\n')
	return strings.TrimSpace(stroka)
}

func prochitatChislo(podskazka string) (int, bool) {
	stroka := prochitatStroku(podskazka)
	chislo, err := strconv.Atoi(stroka)
	if err != nil {
		if stroka != "" {
			fmt.Println("❌ Нужно ввести число")
		}
		return 0, false
	}
	return chislo, true
}

func pokazatMenu(k *Klient) {
	status := "не выполнен вход"
	if k.token != "" {
		status = "вы вошли как " + k.imya + ", роль " + k.rol
	}
	rezhim := "JWT в заголовке"
	if k.rezhimCookie {
		rezhim = "cookie + CSRF"
	}
	fmt.Println()
	fmt.Println("=============== МЕНЮ (" + status + ") ===============")
	fmt.Println("--- Пользователи (REST API по HTTPS) ---")
	fmt.Println(" 1. Войти")
	fmt.Println(" 2. Показать всех пользователей")
	fmt.Println(" 3. Найти пользователя по ID")
	fmt.Println(" 4. Добавить пользователя        (только admin)")
	fmt.Println(" 5. Обновить пользователя        (только admin)")
	fmt.Println(" 6. Удалить пользователя         (только admin)")
	fmt.Println(" 7. Информация о сессии")
	fmt.Println(" 8. Выйти из аккаунта")
	fmt.Println(" 9. Сменить режим авторизации    (сейчас: " + rezhim + ")")
	fmt.Println("--- Криптография ---")
	fmt.Println("11. Вычислить хэш строки")
	fmt.Println("12. Проверить целостность (строка + хэш)")
	fmt.Println("13. AES: зашифровать")
	fmt.Println("14. AES: расшифровать")
	fmt.Println("15. RSA: создать пару ключей и сохранить в файлы")
	fmt.Println("16. RSA: подписать сообщение")
	fmt.Println("17. RSA: проверить подпись")
	fmt.Println("18. Демонстрация: Алиса отправляет подписанные сообщения Бобу")
	fmt.Println("--- Защищённый канал ---")
	fmt.Println("21. Отправить сообщение по TLS (взаимная аутентификация)")
	fmt.Println("--- Тесты ---")
	fmt.Println("31. Несколько клиентов одновременно")
	fmt.Println("32. Автотест всех заданий")
	fmt.Println(" 0. Закрыть программу")
}

func main() {
	// Сертификат CA нужен, чтобы проверять сервер (создаётся сервером при запуске)
	var err error
	pulCA, err = kripto.ZagruzitCA(kripto.PapkaSertifikatov)
	if err != nil {
		fmt.Println("Не найдены сертификаты в папке certs/. Сначала запустите сервер: go run ./server")
		return
	}
	fmt.Println("Клиент. REST API:", adresAPI, " TLS-канал:", adresTLS)
	k := NovyKlient("")

	for {
		pokazatMenu(k)
		switch prochitatStroku("Выберите пункт: ") {
		case "1":
			punktVoyti(k)
		case "2":
			punktPokazatVseh(k)
		case "3":
			punktNayti(k)
		case "4":
			punktDobavit(k)
		case "5":
			punktObnovit(k)
		case "6":
			punktUdalit(k)
		case "7":
			punktKtoYa(k)
		case "8":
			punktVyyti(k)
		case "9":
			punktRezhim(k)
		case "11":
			punktHesh()
		case "12":
			punktCelostnost()
		case "13":
			punktZashifrovat()
		case "14":
			punktRasshifrovat()
		case "15":
			punktSozdatKlyuchi()
		case "16":
			punktPodpisat()
		case "17":
			punktProveritPodpis()
		case "18":
			punktDemoPodpisi()
		case "21":
			punktTLS()
		case "31":
			testNeskolkihKlientov()
		case "32":
			avtoTest()
		case "0":
			fmt.Println("До свидания!")
			return
		default:
			fmt.Println("Нет такого пункта")
		}
	}
}
