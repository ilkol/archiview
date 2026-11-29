package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Column struct {
	Name     string
	DataType string
}

type ForeignKey struct {
	KeyName string

	Table  string
	Column string

	ForeignTable  string
	ForeignColumn string
}

type Table struct {
	Name        string
	Columns     []Column
	ForeignKeys []ForeignKey
}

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

	tables := getTableList(ctx, pool)
	foreignKeys := getForeignKeys(ctx, pool)
	for tableName, key := range foreignKeys {
		if table, found := tables[tableName]; found {
			table.ForeignKeys = append(table.ForeignKeys, key...)
		}
	}

	for _, table := range tables {
		fmt.Printf("--- %v ---\n", table.Name)

		for _, column := range table.Columns {
			fmt.Printf("%v: %v\n", column.Name, column.DataType)
		}

		fmt.Print("------\n\n")
	}
}

func getTableList(ctx context.Context, pool *pgxpool.Pool) map[string]*Table {
	rows, err := pool.Query(ctx, `
	SELECT 
		table_name, 
		column_name, 
		data_type
	FROM information_schema.columns
	WHERE table_schema = 'public'
	ORDER BY table_name, ordinal_position`)
	if err != nil {
		log.Fatalf("%v", err)
	}
	defer rows.Close()

	tablesMap := make(map[string]*Table)

	type TableColumn struct {
		Column
		Table string
	}

	for rows.Next() {
		var column TableColumn
		err := rows.Scan(&column.Table, &column.Name, &column.DataType)
		if err != nil {
			log.Fatal(err)
		}
		if table, found := tablesMap[column.Table]; found {
			table.Columns = append(table.Columns, column.Column)
		} else {
			tablesMap[column.Table] = &Table{
				column.Table,
				[]Column{column.Column},
				make([]ForeignKey, 0)}
		}
	}

	return tablesMap
}

func getForeignKeys(ctx context.Context, pool *pgxpool.Pool) map[string][]ForeignKey {

	rows, err := pool.Query(ctx, `
	SELECT
		tc.constraint_name,
		tc.table_name,
		kcu.column_name,
		ccu.table_name AS foreign_table_name,
		ccu.column_name AS foreign_column_name
	FROM information_schema.table_constraints AS tc
	JOIN information_schema.key_column_usage AS kcu
		ON tc.constraint_name = kcu.constraint_name
		AND tc.table_schema = kcu.table_schema
	JOIN information_schema.constraint_column_usage AS ccu
		ON ccu.constraint_name = tc.constraint_name
		AND ccu.table_schema = tc.table_schema
	WHERE tc.constraint_type = 'FOREIGN KEY';`)
	if err != nil {
		log.Fatalf("%v", err)
	}
	defer rows.Close()

	keys := make(map[string][]ForeignKey)

	for rows.Next() {
		var key ForeignKey
		err := rows.Scan(&key.KeyName, &key.Table, &key.Column, &key.ForeignTable, &key.ForeignColumn)
		if err != nil {
			log.Fatal(err)
		}
		keys[key.Table] = append(keys[key.Table], key)
	}
	return keys
}
