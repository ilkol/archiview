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

	tables, err := getTablesList(ctx, pool)
	if err != nil {
		log.Fatalf("failed to build table list %v", err)
	}

	for _, table := range tables {
		fmt.Printf("--- %v ---\n", table.Name)

		for _, column := range table.Columns {
			fmt.Printf("%v: %v\n", column.Name, column.DataType)
		}

		fmt.Print("------\n\n")
	}
}

type TableColumn struct {
	Column
	Table string
}

func buildTables(columns []TableColumn) map[string]*Table {
	tablesMap := make(map[string]*Table)

	for _, column := range columns {
		if table, found := tablesMap[column.Table]; found {
			table.Columns = append(table.Columns, column.Column)
		} else {
			tablesMap[column.Table] = &Table{
				Name:        column.Table,
				Columns:     []Column{column.Column},
				ForeignKeys: nil}
		}
	}
	return tablesMap
}

// attachForeignKeys прикрепляет ключи из keys к таблицам из tables.
// Колонки ключей не проверяются: должны подаваться уже корректные данные.
func attachForeignKeys(tables map[string]*Table, keys map[string][]ForeignKey) {
	for tableName, key := range keys {
		if table, found := tables[tableName]; found {
			table.ForeignKeys = append(table.ForeignKeys, key...)
		}
	}
}

func getTablesList(ctx context.Context, pool *pgxpool.Pool) (map[string]*Table, error) {
	columns, err := getAllColumns(ctx, pool)
	if err != nil {
		return nil, fmt.Errorf("failed on getting all columns in db: %w", err)
	}
	tables := buildTables(columns)

	foreignKeys, err := getForeignKeys(ctx, pool)
	if err != nil {
		return nil, fmt.Errorf("failed on getting foreign key list: %w", err)
	}
	attachForeignKeys(tables, foreignKeys)

	return tables, nil
}

func getAllColumns(ctx context.Context, pool *pgxpool.Pool) ([]TableColumn, error) {
	rows, err := pool.Query(ctx, `
	SELECT 
		table_name, 
		column_name, 
		data_type
	FROM information_schema.columns
	WHERE table_schema = 'public'
	ORDER BY table_name, ordinal_position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var columns []TableColumn

	for rows.Next() {
		var column TableColumn
		err := rows.Scan(&column.Table, &column.Name, &column.DataType)
		if err != nil {
			return nil, err
		}
		columns = append(columns, column)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return columns, nil
}

func getForeignKeys(ctx context.Context, pool *pgxpool.Pool) (map[string][]ForeignKey, error) {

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
		return nil, err
	}
	defer rows.Close()

	keys := make(map[string][]ForeignKey)

	for rows.Next() {
		var key ForeignKey
		err := rows.Scan(&key.KeyName, &key.Table, &key.Column, &key.ForeignTable, &key.ForeignColumn)
		if err != nil {
			return nil, err
		}
		keys[key.Table] = append(keys[key.Table], key)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return keys, nil
}
