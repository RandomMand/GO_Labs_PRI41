package main

// ЗАЩИЩЁННЫЙ КАНАЛ TLS (задание 4)
// TCP-клиент из прошлой лабораторной, но net.Dial заменён на tls.Dial.
// Клиент:
//   - проверяет сертификат сервера по нашему CA (RootCAs) и имени localhost;
//   - предъявляет серверу свой сертификат (взаимная аутентификация).

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"strings"
	"time"

	"crud/kripto"
)

const adresTLS = "localhost:9443"

// konfigTLS собирает настройки клиента.
//
//	sSertifikatom — предъявлять ли серверу свой сертификат
//	doveryatCA    — проверять ли сервер по нашему CA (false — для теста «чужой сервер»)
func konfigTLS(sSertifikatom, doveryatCA bool) (*tls.Config, error) {
	konfig := &tls.Config{ServerName: "localhost", MinVersion: tls.VersionTLS12}
	if doveryatCA {
		konfig.RootCAs = pulCA
	}
	if sSertifikatom {
		para, err := kripto.ZagruzitParu(kripto.PapkaSertifikatov, "client")
		if err != nil {
			return nil, err
		}
		konfig.Certificates = []tls.Certificate{para}
	}
	return konfig, nil
}

// otpravitPoTLS: подключиться, отправить строку, получить ответ.
// Возвращает ответ и описание соединения.
func otpravitPoTLS(konfig *tls.Config, soobshenie string) (string, string, error) {
	soedinenie, err := tls.Dial("tcp", adresTLS, konfig) // здесь проверяется сертификат СЕРВЕРА
	if err != nil {
		return "", "", err
	}
	defer soedinenie.Close()
	soedinenie.SetDeadline(time.Now().Add(3 * time.Second))

	sostoyanie := soedinenie.ConnectionState()
	sert := sostoyanie.PeerCertificates[0]
	info := fmt.Sprintf("сервер \"%s\", выдан \"%s\", действует до %s, %s",
		sert.Subject.CommonName, sert.Issuer.CommonName,
		sert.NotAfter.Format("02.01.2006"), tls.VersionName(sostoyanie.Version))

	fmt.Fprintln(soedinenie, soobshenie)
	// Если сервер не принял сертификат клиента, ошибка придёт здесь
	otvet, err := bufio.NewReader(soedinenie).ReadString('\n')
	if err != nil {
		return "", info, fmt.Errorf("сервер разорвал соединение: %v", err)
	}
	return strings.TrimSpace(otvet), info, nil
}

func punktTLS() {
	soobshenie := prochitatStroku("Сообщение для сервера: ")
	konfig, err := konfigTLS(true, true)
	if err != nil {
		fmt.Println("❌ Не удалось загрузить сертификат клиента:", err)
		return
	}
	otvet, info, err := otpravitPoTLS(konfig, soobshenie)
	if err != nil {
		fmt.Println("❌", err)
		return
	}
	fmt.Println("🔒 Сертификат сервера проверен:", info)
	fmt.Println("✅ Ответ:", otvet)
}
