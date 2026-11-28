package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/lib/pq"
)

// ===================== OBSHCHIE TIPY =====================

type Polzovatel struct {
	ID      int    `json:"id"`
	Imya    string `json:"name"`
	Email   string `json:"email"`
	Vozrast int    `json:"age"`
}

type Filtr struct {
	Imya       string
	Vozrast    int
	MinVozrast int
	MaxVozrast int
	Stranica   int
	Limit      int
}

type Hranilishe interface {
	Spisok(f Filtr) ([]Polzovatel, int, error)
	Poluchit(id int) (Polzovatel, error)
	Sozdat(p Polzovatel) (Polzovatel, error)
	Obnovit(id int, p Polzovatel) (Polzovatel, error)
	Udalit(id int) error
}

type Obrabotchik func(w http.ResponseWriter, r *http.Request) error

// ===================== ZADANIE 1: BAZOVYI REST API =====================

func zadanie1(hr Hranilishe) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /users", obrabotkaOshibok(spisokPolzovatelei(hr)))
	mux.HandleFunc("GET /users/{id}", obrabotkaOshibok(poluchitPolzovatelya(hr)))
	mux.HandleFunc("POST /users", obrabotkaOshibok(sozdatPolzovatelya(hr)))
	mux.HandleFunc("PUT /users/{id}", obrabotkaOshibok(obnovitPolzovatelya(hr)))
	mux.HandleFunc("DELETE /users/{id}", obrabotkaOshibok(udalitPolzovatelya(hr)))
	mux.HandleFunc("GET /docs", zadanie6)
	return mux
}

func spisokPolzovatelei(hr Hranilishe) Obrabotchik {
	return func(w http.ResponseWriter, r *http.Request) error {
		f, err := zadanie4(r)
		if err != nil {
			return err
		}
		spisok, vsego, err := hr.Spisok(f)
		if err != nil {
			return err
		}
		zapisatJSON(w, http.StatusOK, map[string]any{"data": spisok, "page": f.Stranica, "limit": f.Limit, "total": vsego})
		return nil
	}
}

func poluchitPolzovatelya(hr Hranilishe) Obrabotchik {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := poluchitID(r)
		if err != nil {
			return err
		}
		p, err := hr.Poluchit(id)
		if err != nil {
			return err
		}
		zapisatJSON(w, http.StatusOK, p)
		return nil
	}
}

func sozdatPolzovatelya(hr Hranilishe) Obrabotchik {
	return func(w http.ResponseWriter, r *http.Request) error {
		p, err := schitatTelo(r)
		if err != nil {
			return err
		}
		sozdan, err := hr.Sozdat(p)
		if err != nil {
			return err
		}
		zapisatJSON(w, http.StatusCreated, sozdan)
		return nil
	}
}

func obnovitPolzovatelya(hr Hranilishe) Obrabotchik {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := poluchitID(r)
		if err != nil {
			return err
		}
		p, err := schitatTelo(r)
		if err != nil {
			return err
		}
		obnovlen, err := hr.Obnovit(id, p)
		if err != nil {
			return err
		}
		zapisatJSON(w, http.StatusOK, obnovlen)
		return nil
	}
}

func udalitPolzovatelya(hr Hranilishe) Obrabotchik {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := poluchitID(r)
		if err != nil {
			return err
		}
		if err := hr.Udalit(id); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}

// ===================== ZADANIE 2: BAZA DANNYH =====================

// Esli DATABASE_URL zadan - PostgreSQL, inache khranilishche v pamyati.
func zadanie2() (Hranilishe, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Println("DATABASE_URL ne zadan, ispolzuetsya khranilishche v pamyati")
		return NovoePamyatHranilishe(), nil
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		return nil, err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS users (
		id SERIAL PRIMARY KEY,
		name VARCHAR(100) NOT NULL,
		email VARCHAR(255) NOT NULL UNIQUE,
		age INTEGER NOT NULL CHECK (age >= 0 AND age <= 150)
	)`)
	if err != nil {
		return nil, err
	}
	return &PostgresHranilishe{db: db}, nil
}

type PostgresHranilishe struct {
	db *sql.DB
}

func (h *PostgresHranilishe) Spisok(f Filtr) ([]Polzovatel, int, error) {
	usloviya := []string{}
	args := []any{}
	if f.Imya != "" {
		args = append(args, "%"+f.Imya+"%")
		usloviya = append(usloviya, fmt.Sprintf("name ILIKE $%d", len(args)))
	}
	if f.Vozrast >= 0 {
		args = append(args, f.Vozrast)
		usloviya = append(usloviya, fmt.Sprintf("age = $%d", len(args)))
	}
	if f.MinVozrast >= 0 {
		args = append(args, f.MinVozrast)
		usloviya = append(usloviya, fmt.Sprintf("age >= $%d", len(args)))
	}
	if f.MaxVozrast >= 0 {
		args = append(args, f.MaxVozrast)
		usloviya = append(usloviya, fmt.Sprintf("age <= $%d", len(args)))
	}
	gde := ""
	if len(usloviya) > 0 {
		gde = " WHERE " + strings.Join(usloviya, " AND ")
	}

	var vsego int
	if err := h.db.QueryRow("SELECT COUNT(*) FROM users"+gde, args...).Scan(&vsego); err != nil {
		return nil, 0, err
	}

	args = append(args, f.Limit, (f.Stranica-1)*f.Limit)
	zapros := fmt.Sprintf("SELECT id, name, email, age FROM users%s ORDER BY id LIMIT $%d OFFSET $%d", gde, len(args)-1, len(args))
	rows, err := h.db.Query(zapros, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	rezultat := []Polzovatel{}
	for rows.Next() {
		var p Polzovatel
		if err := rows.Scan(&p.ID, &p.Imya, &p.Email, &p.Vozrast); err != nil {
			return nil, 0, err
		}
		rezultat = append(rezultat, p)
	}
	return rezultat, vsego, rows.Err()
}

func (h *PostgresHranilishe) Poluchit(id int) (Polzovatel, error) {
	var p Polzovatel
	err := h.db.QueryRow("SELECT id, name, email, age FROM users WHERE id = $1", id).
		Scan(&p.ID, &p.Imya, &p.Email, &p.Vozrast)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNeNaiden
	}
	return p, err
}

func (h *PostgresHranilishe) Sozdat(p Polzovatel) (Polzovatel, error) {
	err := h.db.QueryRow("INSERT INTO users (name, email, age) VALUES ($1, $2, $3) RETURNING id",
		p.Imya, p.Email, p.Vozrast).Scan(&p.ID)
	return p, preobrazovatOshibku(err)
}

func (h *PostgresHranilishe) Obnovit(id int, p Polzovatel) (Polzovatel, error) {
	err := h.db.QueryRow("UPDATE users SET name = $1, email = $2, age = $3 WHERE id = $4 RETURNING id",
		p.Imya, p.Email, p.Vozrast, id).Scan(&p.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNeNaiden
	}
	return p, preobrazovatOshibku(err)
}

func (h *PostgresHranilishe) Udalit(id int) error {
	res, err := h.db.Exec("DELETE FROM users WHERE id = $1", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNeNaiden
	}
	return nil
}

func preobrazovatOshibku(err error) error {
	var pe *pq.Error
	if errors.As(err, &pe) && pe.Code == "23505" {
		return &OshibkaAPI{Status: http.StatusConflict, Soobshenie: "email already exists"}
	}
	return err
}

type PamyatHranilishe struct {
	mu        sync.Mutex
	dannye    map[int]Polzovatel
	sleduyuch int
}

func NovoePamyatHranilishe() *PamyatHranilishe {
	return &PamyatHranilishe{dannye: map[int]Polzovatel{}, sleduyuch: 1}
}

func (m *PamyatHranilishe) emailZanyat(email string, krome int) bool {
	for _, p := range m.dannye {
		if p.ID != krome && strings.EqualFold(p.Email, email) {
			return true
		}
	}
	return false
}

func (m *PamyatHranilishe) Spisok(f Filtr) ([]Polzovatel, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	podhodyat := []Polzovatel{}
	for _, p := range m.dannye {
		if f.Imya != "" && !strings.Contains(strings.ToLower(p.Imya), strings.ToLower(f.Imya)) {
			continue
		}
		if (f.Vozrast >= 0 && p.Vozrast != f.Vozrast) ||
			(f.MinVozrast >= 0 && p.Vozrast < f.MinVozrast) ||
			(f.MaxVozrast >= 0 && p.Vozrast > f.MaxVozrast) {
			continue
		}
		podhodyat = append(podhodyat, p)
	}
	sort.Slice(podhodyat, func(i, j int) bool { return podhodyat[i].ID < podhodyat[j].ID })
	vsego := len(podhodyat)
	nachalo := (f.Stranica - 1) * f.Limit
	if nachalo >= vsego {
		return []Polzovatel{}, vsego, nil
	}
	konec := nachalo + f.Limit
	if konec > vsego {
		konec = vsego
	}
	return podhodyat[nachalo:konec], vsego, nil
}

func (m *PamyatHranilishe) Poluchit(id int) (Polzovatel, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.dannye[id]
	if !ok {
		return p, ErrNeNaiden
	}
	return p, nil
}

func (m *PamyatHranilishe) Sozdat(p Polzovatel) (Polzovatel, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.emailZanyat(p.Email, 0) {
		return p, &OshibkaAPI{Status: http.StatusConflict, Soobshenie: "email already exists"}
	}
	p.ID = m.sleduyuch
	m.sleduyuch++
	m.dannye[p.ID] = p
	return p, nil
}

func (m *PamyatHranilishe) Obnovit(id int, p Polzovatel) (Polzovatel, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.dannye[id]; !ok {
		return p, ErrNeNaiden
	}
	if m.emailZanyat(p.Email, id) {
		return p, &OshibkaAPI{Status: http.StatusConflict, Soobshenie: "email already exists"}
	}
	p.ID = id
	m.dannye[id] = p
	return p, nil
}

func (m *PamyatHranilishe) Udalit(id int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.dannye[id]; !ok {
		return ErrNeNaiden
	}
	delete(m.dannye, id)
	return nil
}

// ===================== ZADANIE 3: OSHIBKI I VALIDATSIYA =====================

var ErrNeNaiden = errors.New("not found")

type OshibkaAPI struct {
	Status       int               `json:"-"`
	Soobshenie   string            `json:"error"`
	PolyaOshibok map[string]string `json:"fields,omitempty"`
}

func (e *OshibkaAPI) Error() string {
	return e.Soobshenie
}

func obrabotkaOshibok(h Obrabotchik) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := h(w, r)
		if err == nil {
			return
		}
		var oa *OshibkaAPI
		switch {
		case errors.As(err, &oa):
			zapisatJSON(w, oa.Status, oa)
		case errors.Is(err, ErrNeNaiden):
			zapisatJSON(w, http.StatusNotFound, &OshibkaAPI{Soobshenie: "user not found"})
		default:
			log.Println("internal error:", err)
			zapisatJSON(w, http.StatusInternalServerError, &OshibkaAPI{Soobshenie: "internal server error"})
		}
	}
}

func zadanie3(p Polzovatel) map[string]string {
	pola := map[string]string{}
	if dlina := utf8.RuneCountInString(p.Imya); dlina < 2 || dlina > 100 {
		pola["name"] = "must be between 2 and 100 characters"
	}
	if a, err := mail.ParseAddress(p.Email); err != nil || a.Address != p.Email {
		pola["email"] = "must be a valid email address"
	}
	if p.Vozrast < 0 || p.Vozrast > 150 {
		pola["age"] = "must be between 0 and 150"
	}
	return pola
}

func schitatTelo(r *http.Request) (Polzovatel, error) {
	var p Polzovatel
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return p, &OshibkaAPI{Status: http.StatusBadRequest, Soobshenie: "invalid json body"}
	}
	p.Imya = strings.TrimSpace(p.Imya)
	p.Email = strings.TrimSpace(p.Email)
	if pola := zadanie3(p); len(pola) > 0 {
		return p, &OshibkaAPI{Status: http.StatusUnprocessableEntity, Soobshenie: "validation failed", PolyaOshibok: pola}
	}
	return p, nil
}

func poluchitID(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, &OshibkaAPI{Status: http.StatusBadRequest, Soobshenie: "invalid id"}
	}
	return id, nil
}

func zapisatJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if data != nil {
		_ = json.NewEncoder(w).Encode(data)
	}
}

// ===================== ZADANIE 4: PAGINATSIYA I FILTRATSIYA =====================

func zadanie4(r *http.Request) (Filtr, error) {
	var f Filtr
	var err error
	f.Imya = strings.TrimSpace(r.URL.Query().Get("name"))
	chisla := []struct {
		kluch  string
		cel    *int
		umolch int
	}{
		{"age", &f.Vozrast, -1},
		{"min_age", &f.MinVozrast, -1},
		{"max_age", &f.MaxVozrast, -1},
		{"page", &f.Stranica, 1},
		{"limit", &f.Limit, 10},
	}
	for _, c := range chisla {
		*c.cel = c.umolch
		if s := r.URL.Query().Get(c.kluch); s != "" {
			if *c.cel, err = strconv.Atoi(s); err != nil {
				return f, &OshibkaAPI{Status: http.StatusBadRequest, Soobshenie: "invalid query parameter: " + c.kluch}
			}
		}
	}
	if f.Stranica < 1 {
		return f, &OshibkaAPI{Status: http.StatusBadRequest, Soobshenie: "page must be >= 1"}
	}
	if f.Limit < 1 || f.Limit > 100 {
		return f, &OshibkaAPI{Status: http.StatusBadRequest, Soobshenie: "limit must be between 1 and 100"}
	}
	return f, nil
}

// ===================== ZADANIE 5: TESTIROVANIE API =====================
// Zapusk: go run . test

func zadanie5() {
	h := zadanie1(NovoePamyatHranilishe())
	oshibok := 0

	proverka := func(nazvanie string, ok bool) {
		status := "OK  "
		if !ok {
			status = "FAIL"
			oshibok++
		}
		fmt.Printf("%s %s\n", status, nazvanie)
	}
	zapros := func(metod, url, telo string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(metod, url, strings.NewReader(telo)))
		return w
	}
	spisok := func(url string) (int, int) {
		var otvet struct {
			Data  []Polzovatel `json:"data"`
			Total int          `json:"total"`
		}
		w := zapros("GET", url, "")
		if json.Unmarshal(w.Body.Bytes(), &otvet) != nil {
			return -1, -1
		}
		return len(otvet.Data), otvet.Total
	}

	proverka("POST /users -> 201", zapros("POST", "/users", `{"name":"Ivan Petrov","email":"ivan@example.com","age":25}`).Code == 201)
	zapros("POST", "/users", `{"name":"Anna Ivanova","email":"anna@example.com","age":30}`)
	zapros("POST", "/users", `{"name":"Petr Sidorov","email":"petr@example.com","age":40}`)
	proverka("POST /users dublikat email -> 409", zapros("POST", "/users", `{"name":"Ivan","email":"ivan@example.com","age":20}`).Code == 409)
	proverka("POST /users plohoi email -> 422", zapros("POST", "/users", `{"name":"Ivan","email":"bad","age":20}`).Code == 422)
	proverka("POST /users plohoi vozrast -> 422", zapros("POST", "/users", `{"name":"Ivan","email":"a@b.com","age":-1}`).Code == 422)
	proverka("POST /users plohoi json -> 400", zapros("POST", "/users", `{"name":`).Code == 400)

	kolvo, vsego := spisok("/users")
	proverka("GET /users -> vsego 3", kolvo == 3 && vsego == 3)
	_, vsego = spisok("/users?name=ivan")
	proverka("GET /users?name=ivan -> 2", vsego == 2)
	_, vsego = spisok("/users?min_age=30")
	proverka("GET /users?min_age=30 -> 2", vsego == 2)
	_, vsego = spisok("/users?age=40")
	proverka("GET /users?age=40 -> 1", vsego == 1)
	kolvo, vsego = spisok("/users?limit=2&page=2")
	proverka("GET /users?limit=2&page=2 -> 1 iz 3", kolvo == 1 && vsego == 3)
	proverka("GET /users?limit=0 -> 400", zapros("GET", "/users?limit=0", "").Code == 400)

	proverka("GET /users/1 -> 200", zapros("GET", "/users/1", "").Code == 200)
	proverka("GET /users/999 -> 404", zapros("GET", "/users/999", "").Code == 404)
	proverka("GET /users/abc -> 400", zapros("GET", "/users/abc", "").Code == 400)

	proverka("PUT /users/1 -> 200", zapros("PUT", "/users/1", `{"name":"Ivan Sidorov","email":"ivan@example.com","age":26}`).Code == 200)
	proverka("PUT /users/999 -> 404", zapros("PUT", "/users/999", `{"name":"Ivan","email":"x@y.com","age":20}`).Code == 404)
	proverka("PUT /users/1 plohie dannye -> 422", zapros("PUT", "/users/1", `{"name":"I","email":"x@y.com","age":20}`).Code == 422)

	proverka("DELETE /users/1 -> 204", zapros("DELETE", "/users/1", "").Code == 204)
	proverka("DELETE /users/1 povtorno -> 404", zapros("DELETE", "/users/1", "").Code == 404)
	proverka("GET /users/1 posle udaleniya -> 404", zapros("GET", "/users/1", "").Code == 404)

	proverka("GET /docs -> 200", zapros("GET", "/docs", "").Code == 200)

	if oshibok > 0 {
		fmt.Printf("oshibok: %d\n", oshibok)
		os.Exit(1)
	}
	fmt.Println("vse testy proideny")
}

// ===================== ZADANIE 6: DOKUMENTATSIYA API =====================

const dokumentaciya = `REST API polzovatelei (JSON)

Model: {"id": 1, "name": "Ivan Petrov", "email": "ivan@example.com", "age": 25}
Validatsiya: name 2-100 simvolov, email korrektnyi i unikalnyi, age 0-150

GET    /users        spisok; parametry: name, age, min_age, max_age, page (=1), limit (=10, max 100)
                     primer: curl "http://localhost:8080/users?name=ivan&min_age=18&page=1&limit=5"
GET    /users/{id}   odin polzovatel; 200 / 400 / 404
POST   /users        sozdanie; 201 / 400 / 409 / 422
                     primer: curl -X POST http://localhost:8080/users -d '{"name":"Ivan","email":"i@ex.com","age":25}'
PUT    /users/{id}   obnovlenie; 200 / 400 / 404 / 409 / 422
DELETE /users/{id}   udalenie; 204 / 400 / 404

Oshibka: {"error":"validation failed","fields":{"email":"must be a valid email address"}}
`

func zadanie6(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(dokumentaciya))
}

// ===================== ZAPUSK =====================

func zapusk() {
	if len(os.Args) > 1 && os.Args[1] == "test" {
		zadanie5()
		return
	}
	hr, err := zadanie2()
	if err != nil {
		log.Fatal("database error: ", err)
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Println("server started on :" + port)
	log.Fatal(http.ListenAndServe(":"+port, zadanie1(hr)))
}

func main() {
	zapusk()
}
