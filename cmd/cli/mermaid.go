package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// printMermaid выводит ER-диаграмму в поток.
// Внешние ключи уже отсортированы в attachForeignKeys, колонки выводятся в порядке таблицы.
func printMermaid(w io.Writer, schema Schema) error {
	_, err := fmt.Fprintln(w, "erDiagram")
	if err != nil {
		return err
	}

	tableNames := make([]string, 0, len(schema))
	for name := range schema {
		tableNames = append(tableNames, name)
	}
	slices.Sort(tableNames)

	for _, name := range tableNames {
		table := schema[name]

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

// relationLine описывает связь в синтаксисе Mermaid:
// родительская таблица, кардинальность, тип связи, дочерняя таблица и подпись.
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

// columnKeys возвращает маркеры колонки в порядке, который ожидает Mermaid.
func columnKeys(table *Table, column Column) []string {
	var keys []string
	if slices.Contains(table.PrimaryKey, column.Name) {
		keys = append(keys, "PK")
	}
	if columnInForeignKey(table, column.Name) {
		keys = append(keys, "FK")
	}
	if columnInUniqueKey(table, column.Name) {
		keys = append(keys, "UK")
	}
	return keys
}
