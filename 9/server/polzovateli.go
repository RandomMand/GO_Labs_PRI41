package main

// REST API: данные пользователей и CRUD-обработчики (из прошлой работы).
// Кто и что может делать — решается в avtorizaciya.go.

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Polzovatel struct {
	ID      int    `json:"id"`
	Imya    string `json:"imya"`
	Email   string `json:"email"`
	Vozrast int    `json:"vozrast"`
}

// Server хранит всё состояние. mu защищает данные, потому что
// с сервером одновременно работают несколько клиентов.
type Server struct {
	mu            sync.Mutex
	polzovateli   map[int]Polzovatel
	sleduyushiyID int
	sessii        map[string]*Sessiya // id сессии -> сессия
	sekretJWT     []byte              // ключ для подписи JWT
}

func NovyServer() *Server {
	sekret := make([]byte, 32)
	rand.Read(sekret) // новый при каждом запуске: старые токены перестают работать
	s := &Server{
		polzovateli:   make(map[int]Polzovatel),
		sleduyushiyID: 1,
		sessii:        make(map[string]*Sessiya),
		sekretJWT:     sekret,
	}
	s.dobavitVHranilishe(Polzovatel{Imya: "Анна", Email: "anna@mail.ru", Vozrast: 21})
	s.dobavitVHranilishe(Polzovatel{Imya: "Борис", Email: "boris@mail.ru", Vozrast: 23})
	return s
}

// Таблица маршрутов. Видно сразу, какой маршрут кому доступен.
func (s *Server) marshruty() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("POST /login", s.obrabotchikLogin)                             // все
	m.HandleFunc("POST /logout", s.dostup(lyuboyRol, s.obrabotchikLogout))      // вошедшие
	m.HandleFunc("GET /me", s.dostup(lyuboyRol, s.obrabotchikMe))               // вошедшие
	m.HandleFunc("GET /users", s.dostup(lyuboyRol, s.obrabotchikSpisok))        // вошедшие
	m.HandleFunc("GET /users/{id}", s.dostup(lyuboyRol, s.obrabotchikPoluchit)) // вошедшие
	m.HandleFunc("POST /users", s.dostup(rolAdmin, s.obrabotchikSozdat))        // только admin
	m.HandleFunc("PUT /users/{id}", s.dostup(rolAdmin, s.obrabotchikObnovit))   // только admin
	m.HandleFunc("DELETE /users/{id}", s.dostup(rolAdmin, s.obrabotchikUdalit)) // только admin
	return m
}

// Вызывать только под s.mu (или в конструкторе)
func (s *Server) dobavitVHranilishe(p Polzovatel) Polzovatel {
	p.ID = s.sleduyushiyID
	s.sleduyushiyID++
	s.polzovateli[p.ID] = p
	return p
}

// ===================== ВСПОМОГАТЕЛЬНЫЕ =====================

func otvetitJSON(w http.ResponseWriter, kod int, dannye interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(kod)
	json.NewEncoder(w).Encode(dannye)
}

func otvetitOshibkoy(w http.ResponseWriter, kod int, tekst string) {
	otvetitJSON(w, kod, map[string]string{"oshibka": tekst})
}

func poluchitID(r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	return id, err == nil && id > 0
}

func proveritPolzovatelya(p Polzovatel) string {
	if strings.TrimSpace(p.Imya) == "" {
		return "имя не может быть пустым"
	}
	if !strings.Contains(p.Email, "@") {
		return "неверный email"
	}
	if p.Vozrast < 0 || p.Vozrast > 150 {
		return "возраст должен быть от 0 до 150"
	}
	return ""
}

func logirovanie(sleduyushiy http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nachalo := time.Now()
		sleduyushiy.ServeHTTP(w, r)
		fmt.Printf("[LOG] %s %s, время: %v\n", r.Method, r.URL.Path, time.Since(nachalo))
	})
}

// ===================== CRUD =====================

// GET /users
func (s *Server) obrabotchikSpisok(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	spisok := make([]Polzovatel, 0, len(s.polzovateli))
	for _, p := range s.polzovateli {
		spisok = append(spisok, p)
	}
	s.mu.Unlock()
	sort.Slice(spisok, func(i, j int) bool { return spisok[i].ID < spisok[j].ID })
	otvetitJSON(w, http.StatusOK, spisok)
}

// GET /users/{id}
func (s *Server) obrabotchikPoluchit(w http.ResponseWriter, r *http.Request) {
	id, ok := poluchitID(r)
	if !ok {
		otvetitOshibkoy(w, http.StatusBadRequest, "неверный id")
		return
	}
	s.mu.Lock()
	p, est := s.polzovateli[id]
	s.mu.Unlock()
	if !est {
		otvetitOshibkoy(w, http.StatusNotFound, "пользователь не найден")
		return
	}
	otvetitJSON(w, http.StatusOK, p)
}

// POST /users
func (s *Server) obrabotchikSozdat(w http.ResponseWriter, r *http.Request) {
	var p Polzovatel
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		otvetitOshibkoy(w, http.StatusBadRequest, "неверный формат JSON")
		return
	}
	if oshibka := proveritPolzovatelya(p); oshibka != "" {
		otvetitOshibkoy(w, http.StatusBadRequest, oshibka)
		return
	}
	s.mu.Lock()
	p = s.dobavitVHranilishe(p)
	s.mu.Unlock()
	otvetitJSON(w, http.StatusCreated, p)
}

// PUT /users/{id}
func (s *Server) obrabotchikObnovit(w http.ResponseWriter, r *http.Request) {
	id, ok := poluchitID(r)
	if !ok {
		otvetitOshibkoy(w, http.StatusBadRequest, "неверный id")
		return
	}
	var p Polzovatel
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		otvetitOshibkoy(w, http.StatusBadRequest, "неверный формат JSON")
		return
	}
	if oshibka := proveritPolzovatelya(p); oshibka != "" {
		otvetitOshibkoy(w, http.StatusBadRequest, oshibka)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, est := s.polzovateli[id]; !est {
		otvetitOshibkoy(w, http.StatusNotFound, "пользователь не найден")
		return
	}
	p.ID = id
	s.polzovateli[id] = p
	otvetitJSON(w, http.StatusOK, p)
}

// DELETE /users/{id}
func (s *Server) obrabotchikUdalit(w http.ResponseWriter, r *http.Request) {
	id, ok := poluchitID(r)
	if !ok {
		otvetitOshibkoy(w, http.StatusBadRequest, "неверный id")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, est := s.polzovateli[id]; !est {
		otvetitOshibkoy(w, http.StatusNotFound, "пользователь не найден")
		return
	}
	delete(s.polzovateli, id)
	otvetitJSON(w, http.StatusOK, map[string]string{"status": "пользователь удалён"})
}
