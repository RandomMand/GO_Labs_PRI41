package main

// TCP-СЕРВЕР ЧЕРЕЗ TLS (задание 4)
// Это многопоточный TCP-сервер из прошлой лабораторной. Изменения:
//   - net.Listen заменён на tls.Listen (всё шифруется);
//   - сервер требует от клиента сертификат, подписанный нашим CA
//     (RequireAndVerifyClientCert) — это и есть взаимная аутентификация;
//   - после рукопожатия печатаем, кто подключился (имя из сертификата клиента).

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"strings"
	"sync"
)

type TLSServer struct {
	slushatel   net.Listener
	soedineniya map[net.Conn]bool
	mu          sync.Mutex
	gruppa      sync.WaitGroup
	ostanovlen  bool
	nomer       int
}

func NovyTLSServer() *TLSServer {
	return &TLSServer{soedineniya: make(map[net.Conn]bool)}
}

func (s *TLSServer) Zapustit(adres string, sertifikat tls.Certificate, pulCA *x509.CertPool) error {
	konfig := &tls.Config{
		Certificates: []tls.Certificate{sertifikat},  // чем сервер представляется
		ClientCAs:    pulCA,                          // каким CA доверять при проверке клиента
		ClientAuth:   tls.RequireAndVerifyClientCert, // без сертификата клиента — отказ
		MinVersion:   tls.VersionTLS12,
	}
	slushatel, err := tls.Listen("tcp", adres, konfig)
	if err != nil {
		return err
	}
	s.slushatel = slushatel
	fmt.Println("TLS TCP-сервер (взаимная аутентификация) слушает адрес", adres)
	s.gruppa.Add(1)
	go s.prinimatSoedineniya()
	return nil
}

func (s *TLSServer) prinimatSoedineniya() {
	defer s.gruppa.Done()
	for {
		soedinenie, err := s.slushatel.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		if s.ostanovlen {
			s.mu.Unlock()
			soedinenie.Close()
			return
		}
		s.nomer++
		nomer := s.nomer
		s.soedineniya[soedinenie] = true
		s.gruppa.Add(1)
		s.mu.Unlock()
		go s.obrabotatKlienta(soedinenie, nomer)
	}
}

func (s *TLSServer) obrabotatKlienta(soedinenie net.Conn, nomer int) {
	defer s.gruppa.Done()
	defer s.udalitSoedinenie(soedinenie)

	// Рукопожатие TLS: здесь проверяется сертификат клиента
	tlsSoedinenie := soedinenie.(*tls.Conn)
	if err := tlsSoedinenie.Handshake(); err != nil {
		fmt.Printf("TLS: соединение №%d отклонено: %v\n", nomer, err)
		return
	}
	sostoyanie := tlsSoedinenie.ConnectionState()
	klient := sostoyanie.PeerCertificates[0].Subject.CommonName
	fmt.Printf("TLS: соединение №%d, клиент \"%s\" прошёл проверку сертификата (%s)\n",
		nomer, klient, tls.VersionName(sostoyanie.Version))

	chtenie := bufio.NewReader(soedinenie)
	for {
		stroka, err := chtenie.ReadString('\n')
		if err != nil {
			return
		}
		stroka = strings.TrimSpace(stroka)
		fmt.Printf("TLS: соединение №%d прислало: %s\n", nomer, stroka)
		fmt.Fprintln(soedinenie, "Сервер получил по защищённому каналу: "+stroka)
	}
}

func (s *TLSServer) udalitSoedinenie(soedinenie net.Conn) {
	s.mu.Lock()
	delete(s.soedineniya, soedinenie)
	s.mu.Unlock()
	soedinenie.Close()
}

func (s *TLSServer) Ostanovit() {
	s.mu.Lock()
	s.ostanovlen = true
	s.slushatel.Close()
	for soedinenie := range s.soedineniya {
		soedinenie.Close()
	}
	s.mu.Unlock()
	s.gruppa.Wait()
	fmt.Println("TLS TCP-сервер остановлен")
}
