package main

// СЕРВЕР. Запускает сразу две службы:
//   1. REST API по HTTPS на localhost:8443   (файлы polzovateli.go, avtorizaciya.go)
//   2. TCP-сервер через TLS на localhost:9443 со взаимной проверкой сертификатов (tls_tcp.go)
// При первом запуске создаёт сертификаты в папке certs/ (их же использует клиент).

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"time"

	"crud/kripto"
)

const (
	adresAPI = "localhost:8443"
	adresTLS = "localhost:9443"
)

func main() {
	// Сертификаты (задание 4)
	if !kripto.SertifikatyEst(kripto.PapkaSertifikatov) {
		fmt.Println("Создаю сертификаты в папке", kripto.PapkaSertifikatov+"/ ...")
		if err := kripto.SozdatSertifikaty(kripto.PapkaSertifikatov); err != nil {
			fmt.Println("Ошибка создания сертификатов:", err)
			return
		}
	}
	serverPara, err := kripto.ZagruzitParu(kripto.PapkaSertifikatov, "server")
	if err != nil {
		fmt.Println("Ошибка загрузки сертификата сервера:", err)
		return
	}
	pulCA, err := kripto.ZagruzitCA(kripto.PapkaSertifikatov)
	if err != nil {
		fmt.Println("Ошибка загрузки CA:", err)
		return
	}

	// 1. TCP-сервер через TLS
	tcpServer := NovyTLSServer()
	if err := tcpServer.Zapustit(adresTLS, serverPara, pulCA); err != nil {
		fmt.Println("Ошибка запуска TLS-сервера:", err)
		return
	}

	// 2. REST API через HTTPS
	s := NovyServer()
	apiServer := &http.Server{
		Addr:      adresAPI,
		Handler:   logirovanie(s.marshruty()),
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{serverPara}, MinVersion: tls.VersionTLS12},
	}
	go func() {
		// пути к файлам пустые — сертификат уже лежит в TLSConfig
		if err := apiServer.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
			fmt.Println("Ошибка запуска API:", err)
			os.Exit(1)
		}
	}()
	fmt.Println("REST API запущен на https://" + adresAPI)
	fmt.Println("Учётные записи: admin/admin123 (роль admin), user/user123 (роль user)")
	fmt.Println("Ctrl+C — остановить сервер")

	// Плавная остановка по Ctrl+C
	signaly := make(chan os.Signal, 1)
	signal.Notify(signaly, os.Interrupt)
	<-signaly
	fmt.Println()
	kontekst, otmena := context.WithTimeout(context.Background(), 3*time.Second)
	defer otmena()
	apiServer.Shutdown(kontekst)
	fmt.Println("REST API остановлен")
	tcpServer.Ostanovit()
}
