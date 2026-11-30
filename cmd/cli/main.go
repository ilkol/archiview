package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	db := flag.String("dbname", "", "name of DB")
	user := flag.String("user", "postgres", "DB user")
	password := flag.String("password", "postgres", "DB password")
	host := flag.String("host", "localhost", "ip of DB server")
	port := flag.String("port", "5432", "port of DB server")

	flag.Parse()

	ctx := context.Background()

	var isSet bool
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "dbname" {
			isSet = true
		}
	})

	if !isSet {
		fmt.Fprintln(os.Stderr, "Ошибка: флаг -dbname обязателен")
		flag.Usage()
		os.Exit(1)
	}

	dsn := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", *user, *password, *host, *port, *db)

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("%v", err)
	}
	defer pool.Close()

	schema, err := loadSchema(ctx, pool)
	if err != nil {
		log.Fatalf("failed to load schema: %v", err)
	}

	if err := printMermaid(os.Stdout, schema); err != nil {
		log.Fatalf("failed to print mermaid: %v", err)
	}
}
