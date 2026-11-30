package main

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// loadSchema читает таблицы, колонки и ключи схемы public.
func loadSchema(ctx context.Context, pool *pgxpool.Pool) (Schema, error) {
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

func getPrimaryKeys(ctx context.Context, pool *pgxpool.Pool) (map[string][]Key, error) {
	return getKeys(ctx, pool, "PRIMARY KEY")
}

func getUniqueKeys(ctx context.Context, pool *pgxpool.Pool) (map[string][]Key, error) {
	return getKeys(ctx, pool, "UNIQUE")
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
