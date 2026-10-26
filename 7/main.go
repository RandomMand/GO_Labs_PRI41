package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var vvod = bufio.NewReader(os.Stdin)

func prochitatStroku(podskazka string) string {
	fmt.Print(podskazka)
	stroka, _ := vvod.ReadString('\n')
	return strings.TrimSpace(stroka)
}

func zapustitProstoyTCPServer(adres string, gotov chan bool, zavershen chan bool) {
	slushatel, err := net.Listen("tcp", adres)
	if err != nil {
		fmt.Println("Ошибка запуска сервера:", err)
		gotov <- false
		return
	}
	defer slushatel.Close()
	fmt.Println("TCP-сервер слушает адрес", adres)
	gotov <- true

	soedinenie, err := slushatel.Accept()
	if err != nil {
		fmt.Println("Ошибка соединения:", err)
		zavershen <- true
		return
	}
	defer soedinenie.Close()

	soobshenie, _ := bufio.NewReader(soedinenie).ReadString('\n')
	soobshenie = strings.TrimSpace(soobshenie)
	fmt.Println("Сервер получил сообщение:", soobshenie)
	fmt.Fprintln(soedinenie, "Сервер: сообщение \""+soobshenie+"\" получено")
	zavershen <- true
}

func otpravitTCPSoobshenie(adres string, soobshenie string) string {
	soedinenie, err := net.Dial("tcp", adres)
	if err != nil {
		return "ошибка подключения: " + err.Error()
	}
	defer soedinenie.Close()

	fmt.Fprintln(soedinenie, soobshenie)
	otvet, _ := bufio.NewReader(soedinenie).ReadString('\n')
	return strings.TrimSpace(otvet)
}

type TCPServer struct {
	slushatel   net.Listener
	soedineniya map[net.Conn]bool
	mu          sync.Mutex
	gruppa      sync.WaitGroup
	ostanovlen  bool
	nomer       int
}

func NovyTCPServer() *TCPServer {
	return &TCPServer{soedineniya: make(map[net.Conn]bool)}
}

func (s *TCPServer) Zapustit(adres string) error {
	slushatel, err := net.Listen("tcp", adres)
	if err != nil {
		return err
	}
	s.slushatel = slushatel
	fmt.Println("Многопоточный TCP-сервер слушает адрес", adres)
	s.gruppa.Add(1)
	go s.prinimatSoedineniya()
	return nil
}

func (s *TCPServer) prinimatSoedineniya() {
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

func (s *TCPServer) obrabotatKlienta(soedinenie net.Conn, nomer int) {
	defer s.gruppa.Done()
	defer s.udalitSoedinenie(soedinenie)

	chtenie := bufio.NewReader(soedinenie)
	for {
		stroka, err := chtenie.ReadString('\n')
		if err != nil {
			return
		}
		stroka = strings.TrimSpace(stroka)
		fmt.Printf("Сервер: соединение №%d прислало: %s\n", nomer, stroka)
		fmt.Fprintln(soedinenie, "Сообщение получено: "+stroka)
	}
}

func (s *TCPServer) udalitSoedinenie(soedinenie net.Conn) {
	s.mu.Lock()
	delete(s.soedineniya, soedinenie)
	s.mu.Unlock()
	soedinenie.Close()
}

func (s *TCPServer) KolichestvoSoedineniy() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.soedineniya)
}

func (s *TCPServer) Ostanovit() {
	fmt.Println("Сервер начинает плавную остановку (graceful shutdown)...")
	s.mu.Lock()
	s.ostanovlen = true
	s.slushatel.Close()
	for soedinenie := range s.soedineniya {
		fmt.Fprintln(soedinenie, "Сервер завершает работу, соединение закрывается")
		soedinenie.Close()
	}
	s.mu.Unlock()
	s.gruppa.Wait()
	fmt.Println("Все соединения закрыты, сервер остановлен")
}

func zapustitHTTPServer(adres string, obrabotchik http.Handler) (*http.Server, error) {
	slushatel, err := net.Listen("tcp", adres)
	if err != nil {
		return nil, err
	}
	server := &http.Server{Handler: obrabotchik}
	go server.Serve(slushatel)
	fmt.Println("HTTP-сервер запущен на http://" + adres)
	return server, nil
}

func ostanovitHTTPServer(server *http.Server) {
	kontekst, otmena := context.WithTimeout(context.Background(), 3*time.Second)
	defer otmena()
	server.Shutdown(kontekst)
	fmt.Println("HTTP-сервер остановлен")
}

func obrabotchikHello(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Разрешён только метод GET", http.StatusMethodNotAllowed)
		return
	}
	fmt.Fprintln(w, "Привет! Это HTTP-сервер на Go")
}

func obrabotchikData(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Разрешён только метод POST", http.StatusMethodNotAllowed)
		return
	}
	var dannye map[string]interface{}
	err := json.NewDecoder(r.Body).Decode(&dannye)
	if err != nil {
		http.Error(w, "Неверный формат JSON", http.StatusBadRequest)
		return
	}
	fmt.Println("Сервер получил JSON-данные:")
	for klyuch, znachenie := range dannye {
		fmt.Printf("   %s = %v\n", klyuch, znachenie)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "данные получены"})
}

func obrabotchikTime(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "Текущее время сервера:", time.Now().Format("15:04:05"))
}

func obrabotchikUsers(w http.ResponseWriter, r *http.Request) {
	polzovateli := []string{"Анна", "Борис", "Вера"}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(polzovateli)
}

func logirovanie(sleduyushiy http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nachalo := time.Now()
		sleduyushiy.ServeHTTP(w, r)
		fmt.Printf("[LOG] метод: %s, URL: %s, время выполнения: %v\n", r.Method, r.URL.String(), time.Since(nachalo))
	})
}

func pokazatOtvet(otvet *http.Response) {
	defer otvet.Body.Close()
	telo, _ := io.ReadAll(otvet.Body)
	fmt.Printf("Клиент получил ответ %d: %s\n", otvet.StatusCode, strings.TrimSpace(string(telo)))
}

func vypolnitGET(adres string) {
	fmt.Println("Клиент отправляет GET", adres)
	otvet, err := http.Get(adres)
	if err != nil {
		fmt.Println("Ошибка запроса:", err)
		return
	}
	pokazatOtvet(otvet)
}

func vypolnitPOST(adres string, dannye string) {
	fmt.Println("Клиент отправляет POST", adres, "с данными", dannye)
	otvet, err := http.Post(adres, "application/json", bytes.NewBufferString(dannye))
	if err != nil {
		fmt.Println("Ошибка запроса:", err)
		return
	}
	pokazatOtvet(otvet)
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type Chat struct {
	mu      sync.Mutex
	klienty map[*websocket.Conn]bool
}

func (c *Chat) obrabotatPodkluchenie(w http.ResponseWriter, r *http.Request) {
	soedinenie, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		fmt.Println("Ошибка веб-сокета:", err)
		return
	}
	c.mu.Lock()
	c.klienty[soedinenie] = true
	kolichestvo := len(c.klienty)
	c.mu.Unlock()
	fmt.Println("Чат: подключился новый клиент, всего клиентов:", kolichestvo)

	for {
		_, soobshenie, err := soedinenie.ReadMessage()
		if err != nil {
			break
		}
		fmt.Println("Чат: получено сообщение:", string(soobshenie))
		c.razoslatVsem(soobshenie)
	}

	c.mu.Lock()
	delete(c.klienty, soedinenie)
	c.mu.Unlock()
	soedinenie.Close()
	fmt.Println("Чат: клиент отключился")
}

func (c *Chat) razoslatVsem(soobshenie []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for klient := range c.klienty {
		err := klient.WriteMessage(websocket.TextMessage, soobshenie)
		if err != nil {
			klient.Close()
			delete(c.klienty, klient)
		}
	}
}

func (c *Chat) zakrytVse() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for klient := range c.klienty {
		klient.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseGoingAway, "сервер остановлен"))
		klient.Close()
	}
}

const chatStranica = `<!DOCTYPE html>
<html>
<head><meta charset="utf-8"><title>Чат</title></head>
<body>
<h2>Чат на веб-сокетах</h2>
<div id="soobsheniya" style="border:1px solid #999;height:300px;overflow-y:auto;padding:5px;margin-bottom:5px"></div>
<input id="tekst" placeholder="Введите сообщение" style="width:300px">
<button onclick="otpravit()">Отправить</button>
<script>
var ws = new WebSocket("ws://" + location.host + "/ws");
ws.onmessage = function(e) {
  var stroka = document.createElement("div");
  stroka.textContent = e.data;
  var spisok = document.getElementById("soobsheniya");
  spisok.appendChild(stroka);
  spisok.scrollTop = spisok.scrollHeight;
};
function otpravit() {
  var pole = document.getElementById("tekst");
  if (pole.value !== "") {
    ws.send(pole.value);
    pole.value = "";
  }
}
document.getElementById("tekst").addEventListener("keydown", function(e) {
  if (e.key === "Enter") otpravit();
});
</script>
</body>
</html>`

func otpravitVChat(klient *websocket.Conn, tekst string) {
	fmt.Println("Отправка в чат:", tekst)
	klient.WriteMessage(websocket.TextMessage, []byte(tekst))
}

func prochitatIzChata(klient *websocket.Conn, imya string) {
	klient.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, soobshenie, err := klient.ReadMessage()
	if err != nil {
		fmt.Println(imya, "не получил сообщение:", err)
		return
	}
	fmt.Println(imya, "получил из чата:", string(soobshenie))
}

func zadanie1i2() {
	fmt.Println("Задание 1:")
	adres := "localhost:8081"
	gotov := make(chan bool, 1)
	zavershen := make(chan bool, 1)
	go zapustitProstoyTCPServer(adres, gotov, zavershen)
	if !<-gotov {
		return
	}

	fmt.Println()
	fmt.Println("Задание 2:")
	soobshenie := prochitatStroku("Введите сообщение для сервера: ")
	otvet := otpravitTCPSoobshenie(adres, soobshenie)
	<-zavershen
	fmt.Println("Клиент получил ответ:", otvet)
	fmt.Println("Клиент завершил соединение")
}

func zadanie3() {
	fmt.Println("Задание 3:")
	adres := "localhost:8082"
	server := NovyTCPServer()
	err := server.Zapustit(adres)
	if err != nil {
		fmt.Println("Ошибка запуска сервера:", err)
		return
	}

	var gruppa sync.WaitGroup
	imena := []string{"Клиент-1", "Клиент-2", "Клиент-3"}
	for _, imya := range imena {
		gruppa.Add(1)
		go func(imya string) {
			defer gruppa.Done()
			otvet := otpravitTCPSoobshenie(adres, "Привет от "+imya)
			fmt.Println(imya, "получил ответ:", otvet)
		}(imya)
	}
	gruppa.Wait()

	ozhidayushiy, err := net.Dial("tcp", adres)
	if err != nil {
		fmt.Println("Ошибка подключения:", err)
		server.Ostanovit()
		return
	}
	time.Sleep(200 * time.Millisecond)
	fmt.Println("Активных соединений перед остановкой:", server.KolichestvoSoedineniy())

	rezultat := make(chan string, 1)
	go func() {
		stroka, _ := bufio.NewReader(ozhidayushiy).ReadString('\n')
		rezultat <- strings.TrimSpace(stroka)
	}()

	server.Ostanovit()
	fmt.Println("Ожидающий клиент получил:", <-rezultat)
	ozhidayushiy.Close()
}

func zadanie4() {
	fmt.Println("Задание 4:")
	adres := "localhost:8083"
	marshruty := http.NewServeMux()
	marshruty.HandleFunc("/hello", obrabotchikHello)
	marshruty.HandleFunc("/data", obrabotchikData)

	server, err := zapustitHTTPServer(adres, marshruty)
	if err != nil {
		fmt.Println("Ошибка запуска сервера:", err)
		return
	}
	vypolnitGET("http://" + adres + "/hello")
	vypolnitPOST("http://"+adres+"/data", `{"name":"Иван","group":"ПрИ-41","course":4}`)
	ostanovitHTTPServer(server)
}

func zadanie5() {
	fmt.Println("Задание 5:")
	adres := "localhost:8084"
	marshruty := http.NewServeMux()
	marshruty.HandleFunc("/hello", obrabotchikHello)
	marshruty.HandleFunc("/data", obrabotchikData)
	marshruty.HandleFunc("/time", obrabotchikTime)
	marshruty.HandleFunc("/users", obrabotchikUsers)

	server, err := zapustitHTTPServer(adres, logirovanie(marshruty))
	if err != nil {
		fmt.Println("Ошибка запуска сервера:", err)
		return
	}
	vypolnitGET("http://" + adres + "/hello")
	vypolnitPOST("http://"+adres+"/data", `{"tovar":"ноутбук","cena":55000}`)
	vypolnitGET("http://" + adres + "/time")
	vypolnitGET("http://" + adres + "/users")
	vypolnitGET("http://" + adres + "/neizvestno")
	ostanovitHTTPServer(server)
}

func zadanie6() {
	fmt.Println("Задание 6:")
	adres := "localhost:8085"
	chat := &Chat{klienty: make(map[*websocket.Conn]bool)}
	marshruty := http.NewServeMux()
	marshruty.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, chatStranica)
	})
	marshruty.HandleFunc("/ws", chat.obrabotatPodkluchenie)

	server, err := zapustitHTTPServer(adres, marshruty)
	if err != nil {
		fmt.Println("Ошибка запуска сервера:", err)
		return
	}

	anna, _, err := websocket.DefaultDialer.Dial("ws://"+adres+"/ws", nil)
	if err != nil {
		fmt.Println("Ошибка подключения:", err)
		ostanovitHTTPServer(server)
		return
	}
	boris, _, err := websocket.DefaultDialer.Dial("ws://"+adres+"/ws", nil)
	if err != nil {
		fmt.Println("Ошибка подключения:", err)
		anna.Close()
		ostanovitHTTPServer(server)
		return
	}
	time.Sleep(200 * time.Millisecond)

	otpravitVChat(anna, "Анна: Всем привет!")
	prochitatIzChata(anna, "Анна")
	prochitatIzChata(boris, "Борис")

	otpravitVChat(boris, "Борис: Привет, Анна!")
	prochitatIzChata(anna, "Анна")
	prochitatIzChata(boris, "Борис")

	anna.Close()
	boris.Close()
	time.Sleep(200 * time.Millisecond)

	fmt.Println()
	fmt.Println("Откройте http://" + adres + " в нескольких вкладках браузера и пообщайтесь в чате")
	prochitatStroku("Нажмите Enter, чтобы остановить сервер чата...")
	chat.zakrytVse()
	ostanovitHTTPServer(server)
}

func main() {
	zadanie1i2()
	fmt.Println()
	zadanie3()
	fmt.Println()
	zadanie4()
	fmt.Println()
	zadanie5()
	fmt.Println()
	zadanie6()
}
