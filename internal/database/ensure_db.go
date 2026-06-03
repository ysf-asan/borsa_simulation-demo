package database

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"strings"

	"github.com/lib/pq"
)

// EnsureDatabase hedef veritabanı yoksa postgres üzerinden CREATE DATABASE dener (yetki gerekir).
func EnsureDatabase(host, user, password, targetDB string) {
	if targetDB == "" || targetDB == "postgres" {
		return
	}
	hostPort := host
	if !strings.Contains(host, ":") {
		hostPort = net.JoinHostPort(host, "5432")
	}
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, password),
		Host:   hostPort,
		Path:   "/postgres",
	}
	q := url.Values{}
	q.Set("sslmode", "require")
	u.RawQuery = q.Encode()

	admin, err := sql.Open("postgres", u.String())
	if err != nil {
		log.Printf("EnsureDatabase: admin bağlantısı açılamadı: %v", err)
		return
	}
	defer admin.Close()

	if err := admin.Ping(); err != nil {
		log.Printf("EnsureDatabase: postgres DB ping: %v", err)
		return
	}

	var dummy int
	err = admin.QueryRow(`SELECT 1 FROM pg_database WHERE datname = $1`, targetDB).Scan(&dummy)
	if err == nil {
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		log.Printf("EnsureDatabase: pg_database sorgusu: %v", err)
		return
	}

	qname := pq.QuoteIdentifier(targetDB)
	_, err = admin.Exec(fmt.Sprintf("CREATE DATABASE %s", qname))
	if err != nil {
		log.Printf("EnsureDatabase: '%s' oluşturulamadı (RDS konsolundan elle oluşturun): %v", targetDB, err)
		return
	}
	fmt.Printf("✅ PostgreSQL veritabanı oluşturuldu: %s\n", targetDB)
}
