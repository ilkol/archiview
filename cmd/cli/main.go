package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Column struct {
	Name       string
	DataType   string
	IsNullable bool
}

type ForeignKey struct {
	KeyName string

	Table   string
	Columns []string

	ForeignTable   string
	ForeignColumns []string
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

	if err := printMermaid(os.Stdout, tables); err != nil {
		log.Fatalf("failed to print mermaid: %v", err)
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
// Ключи добавляются, отсортированные по KeyName.
func attachForeignKeys(tables map[string]*Table, keys map[string][]ForeignKey) {
	for tableName, key := range keys {
		if table, found := tables[tableName]; found {
			table.ForeignKeys = append(table.ForeignKeys, key...)
			slices.SortFunc(table.ForeignKeys, func(a, b ForeignKey) int {
				return strings.Compare(a.KeyName, b.KeyName)
			})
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
		data_type,
		is_nullable = 'YES'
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
		err := rows.Scan(&column.Table, &column.Name, &column.DataType, &column.IsNullable)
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
		kcu.constraint_name,
		kcu.table_name,
		kcu.column_name,
		ccu.table_name AS foreign_table_name,
		ccu.column_name AS foreign_column_name
	FROM information_schema.key_column_usage AS kcu
	JOIN information_schema.referential_constraints AS rc
		ON rc.constraint_name = kcu.constraint_name
		AND rc.constraint_schema = kcu.constraint_schema
	JOIN information_schema.key_column_usage AS ccu
		ON ccu.constraint_name = rc.unique_constraint_name
		AND ccu.constraint_schema = rc.unique_constraint_schema
		AND ccu.ordinal_position = kcu.position_in_unique_constraint
	WHERE kcu.table_schema = 'public'
	ORDER BY kcu.constraint_name, kcu.ordinal_position;`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type fkID struct {
		table string
		name  string
	}

	keys := make(map[string][]ForeignKey)
	index := make(map[fkID]int)

	for rows.Next() {
		var name, table, column, foreignTable, foreignColumn string
		if err := rows.Scan(&name, &table, &column, &foreignTable, &foreignColumn); err != nil {
			return nil, err
		}

		id := fkID{table: table, name: name}
		i, found := index[id]
		if !found {
			i = len(keys[table])
			index[id] = i
			keys[table] = append(keys[table], ForeignKey{
				KeyName:      name,
				Table:        table,
				ForeignTable: foreignTable,
			})
		}
		fk := &keys[table][i]
		fk.Columns = append(fk.Columns, column)
		fk.ForeignColumns = append(fk.ForeignColumns, foreignColumn)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return keys, nil
}

func normalizeDataType(typeName string) string {
	switch typeName {
	case "character varying":
		return "varchar"
	case "timestamp with time zone":
		return "timestamptz"
	default:
		return strings.ReplaceAll(typeName, " ", "_")
	}
}

// printMermaid выводит ER-диаграмму в поток.
// Внешние ключи уже отсортированы в attachForeignKeys, колонки выводятся в порядке таблицы.
func printMermaid(w io.Writer, tables map[string]*Table) error {
	_, err := fmt.Fprintln(w, "erDiagram")
	if err != nil {
		return err
	}

	tableNames := make([]string, 0, len(tables))
	for k := range tables {
		tableNames = append(tableNames, k)
	}
	slices.Sort(tableNames)

	for _, name := range tableNames {
		table := tables[name]

		for _, fk := range table.ForeignKeys {
			_, err = fmt.Fprintf(w, "\t%s ||--o{ %s : refs\n", fk.ForeignTable, fk.Table)
			if err != nil {
				return err
			}
		}

		_, err = fmt.Fprintf(w, "\t%s {\n", table.Name)
		if err != nil {
			return err
		}
		for _, column := range table.Columns {
			_, err = fmt.Fprintf(w, "\t\t%s", normalizeDataType(column.DataType))
			if err != nil {
				return err
			}
			if column.IsNullable {
				_, err = fmt.Fprint(w, "?")
				if err != nil {
					return err
				}
			}
			_, err = fmt.Fprintf(w, " %s\n", column.Name)
			if err != nil {
				return err
			}
		}
		_, err = fmt.Fprintln(w, "\t}")
		if err != nil {
			return err
		}
	}
	return nil
}
