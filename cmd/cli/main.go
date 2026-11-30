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

type Key struct {
	KeyName string

	Table   string
	Columns []string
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
	PrimaryKey  []string
	UniqueKeys  [][]string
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

	primaryKeys, err := getPrimaryKeys(ctx, pool)
	if err != nil {
		return nil, fmt.Errorf("failed on getting primary key list: %w", err)
	}
	attachPrimaryKeys(tables, primaryKeys)

	uniqueKeys, err := getUniqueKeys(ctx, pool)
	if err != nil {
		return nil, fmt.Errorf("failed on getting unique key list: %w", err)
	}
	attachUniqueKeys(tables, uniqueKeys)

	return tables, nil
}

func getPrimaryKeys(ctx context.Context, pool *pgxpool.Pool) (map[string][]Key, error) {
	return getKeys(ctx, pool, "PRIMARY KEY")
}
func getUniqueKeys(ctx context.Context, pool *pgxpool.Pool) (map[string][]Key, error) {
	return getKeys(ctx, pool, "UNIQUE")
}

func attachPrimaryKeys(tables map[string]*Table, keys map[string][]Key) {
	for tableName, list := range keys {
		if table, found := tables[tableName]; found && len(list) > 0 {
			table.PrimaryKey = list[0].Columns
		}
	}
}

func attachUniqueKeys(tables map[string]*Table, keys map[string][]Key) {
	for tableName, list := range keys {
		if table, found := tables[tableName]; found {
			for _, key := range list {
				table.UniqueKeys = append(table.UniqueKeys, key.Columns)
			}
		}
	}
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

type keyRow struct {
	KeyName string
	Table   string
	Column  string
}

func groupKeys(rows []keyRow) map[string][]Key {
	type keyID struct {
		table string
		name  string
	}

	keys := make(map[string][]Key)
	index := make(map[keyID]int)

	for _, row := range rows {

		id := keyID{table: row.Table, name: row.KeyName}
		i, found := index[id]
		if !found {
			i = len(keys[row.Table])
			index[id] = i
			keys[row.Table] = append(keys[row.Table], Key{
				KeyName: row.KeyName,
				Table:   row.Table,
			})
		}
		fk := &keys[row.Table][i]
		fk.Columns = append(fk.Columns, row.Column)
	}

	return keys
}

func getKeys(ctx context.Context, pool *pgxpool.Pool, constraintType string) (map[string][]Key, error) {
	rows, err := pool.Query(ctx, `
	SELECT 
		tc.constraint_name, 
		tc.table_name, 
		kcu.column_name
	FROM information_schema.table_constraints AS tc
	JOIN information_schema.key_column_usage AS kcu
		ON kcu.constraint_name = tc.constraint_name
		AND kcu.constraint_schema = tc.constraint_schema
		AND kcu.table_name = tc.table_name
	WHERE tc.constraint_type = $1
		AND tc.table_schema = 'public'
	ORDER BY 
		tc.constraint_name, 
		kcu.ordinal_position;`, constraintType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var keys []keyRow

	for rows.Next() {
		var key keyRow
		if err := rows.Scan(&key.KeyName, &key.Table, &key.Column); err != nil {
			return nil, err
		}

		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return groupKeys(keys), nil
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
			_, err = fmt.Fprintf(w, "\t%s\n", relationLine(table, fk))
			if err != nil {
				return err
			}
		}

		_, err = fmt.Fprintf(w, "\t%s {\n", table.Name)
		if err != nil {
			return err
		}
		for _, column := range table.Columns {
			var b strings.Builder
			b.WriteString(normalizeDataType(column.DataType))
			if column.IsNullable {
				b.WriteString("?")
			}
			b.WriteString(" ")
			b.WriteString(column.Name)
			if keys := columnKeys(table, column); len(keys) > 0 {
				b.WriteString(" ")
				b.WriteString(strings.Join(keys, ","))
			}
			if _, err := fmt.Fprintf(w, "\t\t%s\n", b.String()); err != nil {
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

// relationLine описывает связь в синтаксисе Mermaid:
func relationLine(table *Table, fk ForeignKey) string {
	left := "||"
	if fkIsOptional(table, fk) {
		left = "|o"
	}

	relation := ".."
	if fkIsIdentifying(table, fk) {
		relation = "--"
	}

	right := "o{"
	if fkIsUnique(table, fk) {
		right = "o|"
	}

	label := fk.KeyName
	if label == "" {
		label = strings.Join(fk.Columns, ",")
	}

	return fmt.Sprintf("%s %s%s%s %s : %s", fk.ForeignTable, left, relation, right, fk.Table, label)
}

// fkIsOptional определяет является ли связь обязательной
// Связь необязательная, если хотя бы одна колонка ключа может быть NULL.
func fkIsOptional(table *Table, fk ForeignKey) bool {
	for _, name := range fk.Columns {
		if columnIsNullable(table, name) {
			return true
		}
	}
	return false
}

func columnIsNullable(table *Table, name string) bool {
	for _, column := range table.Columns {
		if column.Name == name {
			return column.IsNullable
		}
	}
	return false
}

// fkIsIdentifying: внешний ключ входит в первичный ключ дочерней таблицы.
func fkIsIdentifying(table *Table, fk ForeignKey) bool {
	return columnsCover(table.PrimaryKey, fk.Columns)
}

// fkIsUnique: связь один к одному, если колонки ключа содержат все колонки
// первичного или уникального ключа, то есть каждая строка ссылается на одну.
func fkIsUnique(table *Table, fk ForeignKey) bool {
	if columnsCover(table.PrimaryKey, fk.Columns) {
		return true
	}
	for _, key := range table.UniqueKeys {
		if columnsCover(key, fk.Columns) {
			return true
		}
	}
	return false
}

// columnsCover сообщает, что все колонки set присутствуют в cols.
func columnsCover(set, cols []string) bool {
	if len(set) == 0 {
		return false
	}

	in := make(map[string]struct{}, len(cols))
	for _, name := range cols {
		in[name] = struct{}{}
	}
	for _, name := range set {
		if _, found := in[name]; !found {
			return false
		}
	}
	return true
}

func columnKeys(table *Table, column Column) []string {
	var keys []string
	if slices.Contains(table.PrimaryKey, column.Name) {
		keys = append(keys, "PK")
	}
	if isForeignKeyColumn(table, column.Name) {
		keys = append(keys, "FK")
	}
	if isUniqueKeyColumn(table, column.Name) {
		keys = append(keys, "UK")
	}
	return keys
}

func isForeignKeyColumn(table *Table, name string) bool {
	for _, fk := range table.ForeignKeys {
		if slices.Contains(fk.Columns, name) {
			return true
		}
	}
	return false
}
func isUniqueKeyColumn(table *Table, name string) bool {
	for _, keys := range table.UniqueKeys {
		if slices.Contains(keys, name) {
			return true
		}
	}
	return false
}
