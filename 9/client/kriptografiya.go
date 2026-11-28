package main

// КРИПТОГРАФИЯ В МЕНЮ (задания 1–3)
// Сами алгоритмы — в пакете kripto, здесь только ввод/вывод.

import (
	"fmt"
	"path/filepath"

	"crud/kripto"
)

const papkaKlyuchey = "keys"

// ===================== ЗАДАНИЕ 1: ХЭШИРОВАНИЕ =====================

func punktHesh() {
	stroka := prochitatStroku("Строка: ")
	fmt.Println("Алгоритм:")
	for i, a := range kripto.Algoritmy {
		fmt.Printf("  %d. %s\n", i+1, a)
	}
	fmt.Printf("  %d. все сразу\n", len(kripto.Algoritmy)+1)
	vybor, ok := prochitatChislo("Выбор (Enter — SHA-256): ")
	if !ok {
		vybor = 3 // SHA-256 по умолчанию
	}

	vybrannye := kripto.Algoritmy
	if vybor >= 1 && vybor <= len(kripto.Algoritmy) {
		vybrannye = kripto.Algoritmy[vybor-1 : vybor]
	}
	for _, algoritm := range vybrannye {
		hesh, _ := kripto.Heshirovat(algoritm, stroka)
		fmt.Printf("%-8s %s\n", algoritm+":", hesh)
	}
}

func punktCelostnost() {
	stroka := prochitatStroku("Строка: ")
	hesh := prochitatStroku("Хэш: ")
	algoritm, sovpadaet, err := kripto.ProveritCelostnost(stroka, hesh)
	if err != nil {
		fmt.Println("❌", err)
		return
	}
	if sovpadaet {
		fmt.Printf("✅ Хэш совпадает (%s): данные не изменены\n", algoritm)
	} else {
		fmt.Printf("❌ Хэш НЕ совпадает (%s): данные изменены или хэш от другой строки\n", algoritm)
	}
}

// ===================== ЗАДАНИЕ 2: AES =====================

func punktZashifrovat() {
	tekst := prochitatStroku("Строка: ")
	klyuch := prochitatStroku("Секретный ключ: ")
	shifr, err := kripto.Zashifrovat(tekst, klyuch)
	if err != nil {
		fmt.Println("❌", err)
		return
	}
	fmt.Println("✅ Зашифровано (скопируйте для расшифровки):")
	fmt.Println(shifr)
}

func punktRasshifrovat() {
	shifr := prochitatStroku("Зашифрованная строка: ")
	klyuch := prochitatStroku("Секретный ключ: ")
	tekst, err := kripto.Rasshifrovat(shifr, klyuch)
	if err != nil {
		fmt.Println("❌", err)
		return
	}
	fmt.Println("✅ Расшифровано:", tekst)
}

// ===================== ЗАДАНИЕ 3: RSA И ПОДПИСЬ =====================

func punktSozdatKlyuchi() {
	if err := kripto.SozdatKlyuchi(papkaKlyuchey); err != nil {
		fmt.Println("❌", err)
		return
	}
	fmt.Println("✅ Ключи RSA-2048 сохранены:")
	fmt.Println("   закрытый:", filepath.Join(papkaKlyuchey, kripto.FaylZakrytogo), "(никому не передавать)")
	fmt.Println("   открытый:", filepath.Join(papkaKlyuchey, kripto.FaylOtkrytogo), "(можно раздавать)")
}

func punktPodpisat() {
	klyuch, err := kripto.ZagruzitZakrytyKlyuch(filepath.Join(papkaKlyuchey, kripto.FaylZakrytogo))
	if err != nil {
		fmt.Println("❌ Нет закрытого ключа, сначала создайте ключи:", err)
		return
	}
	soobshenie := prochitatStroku("Сообщение: ")
	podpis, err := kripto.Podpisat(soobshenie, klyuch)
	if err != nil {
		fmt.Println("❌", err)
		return
	}
	fmt.Println("✅ Подпись (скопируйте для проверки):")
	fmt.Println(podpis)
}

func punktProveritPodpis() {
	klyuch, err := kripto.ZagruzitOtkrytyKlyuch(filepath.Join(papkaKlyuchey, kripto.FaylOtkrytogo))
	if err != nil {
		fmt.Println("❌ Нет открытого ключа, сначала создайте ключи:", err)
		return
	}
	soobshenie := prochitatStroku("Сообщение: ")
	podpis := prochitatStroku("Подпись: ")
	if kripto.ProveritPodpis(soobshenie, podpis, klyuch) {
		fmt.Println("✅ Подпись верна: сообщение написал владелец ключа и его не меняли")
	} else {
		fmt.Println("❌ Подпись неверна: сообщение изменено или подписано другим ключом")
	}
}

// PodpisannoeSoobshenie — то, что одна сторона передаёт другой
type PodpisannoeSoobshenie struct {
	Tekst  string
	Podpis string
}

// Демонстрация: Алиса подписывает сообщения своим закрытым ключом и отправляет Бобу.
// Боб заранее получил открытый ключ Алисы и проверяет каждое сообщение.
// По дороге «злоумышленник» подменяет одно сообщение — Боб это обнаруживает.
// Стороны — две горутины, «сеть» между ними — канал.
func punktDemoPodpisi() {
	if err := kripto.SozdatKlyuchi(filepath.Join(papkaKlyuchey, "alisa")); err != nil {
		fmt.Println("❌", err)
		return
	}
	zakrytyAlisy, _ := kripto.ZagruzitZakrytyKlyuch(filepath.Join(papkaKlyuchey, "alisa", kripto.FaylZakrytogo))
	otkrytyAlisy, _ := kripto.ZagruzitOtkrytyKlyuch(filepath.Join(papkaKlyuchey, "alisa", kripto.FaylOtkrytogo))
	fmt.Println("Алиса создала ключи и передала Бобу открытый ключ (keys/alisa/public.pem)")

	set := make(chan PodpisannoeSoobshenie)
	gotovo := make(chan bool)

	// Сторона 2: Боб
	go func() {
		for s := range set {
			if kripto.ProveritPodpis(s.Tekst, s.Podpis, otkrytyAlisy) {
				fmt.Printf("   Боб: ✅ \"%s\" — подпись верна, принимаю\n", s.Tekst)
			} else {
				fmt.Printf("   Боб: ❌ \"%s\" — подпись НЕ верна, отклоняю!\n", s.Tekst)
			}
		}
		gotovo <- true
	}()

	// Сторона 1: Алиса
	soobsheniya := []string{"Привет, Боб!", "Переведи 100 тенге", "Встречаемся в 18:00"}
	for i, tekst := range soobsheniya {
		podpis, _ := kripto.Podpisat(tekst, zakrytyAlisy)
		paket := PodpisannoeSoobshenie{Tekst: tekst, Podpis: podpis}
		fmt.Printf("Алиса отправляет: \"%s\" + подпись %s...\n", tekst, podpis[:16])
		if i == 1 {
			paket.Tekst = "Переведи 100000 тенге" // подмена по дороге
			fmt.Printf("   Злоумышленник подменил текст на \"%s\"\n", paket.Tekst)
		}
		set <- paket
	}
	close(set)
	<-gotovo
}
