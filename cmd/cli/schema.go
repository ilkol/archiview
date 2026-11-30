package main

import (
	"slices"
	"strings"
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

// Schema — все таблицы базы, сгруппированные по имени.
type Schema map[string]*Table

type TableColumn struct {
	Column
	Table string
}

func buildTables(columns []TableColumn) Schema {
	tablesMap := make(Schema)

	for _, column := range columns {
		if table, found := tablesMap[column.Table]; found {
			table.Columns = append(table.Columns, column.Column)
		} else {
			tablesMap[column.Table] = &Table{
				Name:    column.Table,
				Columns: []Column{column.Column},
			}
		}
	}
	return tablesMap
}

func attachPrimaryKeys(tables Schema, keys map[string][]Key) {
	for tableName, list := range keys {
		if table, found := tables[tableName]; found && len(list) > 0 {
			table.PrimaryKey = list[0].Columns
		}
	}
}

func attachUniqueKeys(tables Schema, keys map[string][]Key) {
	for tableName, list := range keys {
		if table, found := tables[tableName]; found {
			for _, key := range list {
				table.UniqueKeys = append(table.UniqueKeys, key.Columns)
			}
		}
	}
}

// attachForeignKeys прикрепляет ключи из keys к таблицам из tables.
// Колонки ключей не проверяются: должны подаваться уже корректные данные.
// Ключи добавляются, отсортированные по KeyName.
func attachForeignKeys(tables Schema, keys map[string][]ForeignKey) {
	for tableName, key := range keys {
		if table, found := tables[tableName]; found {
			table.ForeignKeys = append(table.ForeignKeys, key...)
			slices.SortFunc(table.ForeignKeys, func(a, b ForeignKey) int {
				return strings.Compare(a.KeyName, b.KeyName)
			})
		}
	}
}

// keyRow — одна строка каталога: колонка, входящая в ключ.
type keyRow struct {
	KeyName string
	Table   string
	Column  string
}

// groupKeys собирает строки в ключи: одна запись на ограничение,
// колонки сохраняются в порядке строк.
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

// fkIsOptional: связь необязательная, если хотя бы одна колонка ключа может быть NULL.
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

func columnInForeignKey(table *Table, name string) bool {
	for _, fk := range table.ForeignKeys {
		if slices.Contains(fk.Columns, name) {
			return true
		}
	}
	return false
}

func columnInUniqueKey(table *Table, name string) bool {
	for _, key := range table.UniqueKeys {
		if slices.Contains(key, name) {
			return true
		}
	}
	return false
}
