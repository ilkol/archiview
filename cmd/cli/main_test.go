package main

import (
	"reflect"
	"testing"
)

func TestBuildTables(t *testing.T) {
	tests := []struct {
		name    string
		columns []TableColumn
		want    map[string]*Table
	}{
		{
			name:    "пустой ввод",
			columns: nil,
			want:    map[string]*Table{},
		},
		{
			name: "два столбца одной таблицы",
			columns: []TableColumn{
				{Table: "users", Column: Column{Name: "id", DataType: "integer"}},
				{Table: "users", Column: Column{Name: "email", DataType: "character varying"}},
			},
			want: newUsers(),
		},
		{
			name: "два столбца разных таблицы",
			columns: []TableColumn{
				{Table: "users", Column: Column{Name: "id", DataType: "integer"}},
				{Table: "accounts", Column: Column{Name: "email", DataType: "character varying"}},
			},
			want: map[string]*Table{
				"users": {
					Name: "users",
					Columns: []Column{
						{Name: "id", DataType: "integer"},
					},
				},
				"accounts": {
					Name: "accounts",
					Columns: []Column{
						{Name: "email", DataType: "character varying"},
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildTables(tt.columns)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("buildTables() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func newUsers() map[string]*Table {
	return map[string]*Table{
		"users": {
			Name: "users",
			Columns: []Column{
				{Name: "id", DataType: "integer"},
				{Name: "email", DataType: "character varying"},
			},
		},
	}
}

func TestAttachForeignKeys(t *testing.T) {

	tests := []struct {
		name   string
		tables map[string]*Table
		keys   map[string][]ForeignKey
		want   map[string]*Table
	}{
		{
			name:   "пустой ввод",
			tables: nil,
			keys:   nil,
			want:   nil,
		},
		{
			name:   "пустой массив ключей",
			tables: newUsers(),
			keys:   nil,
			want:   newUsers(),
		},
		{
			name:   "простые существущие колонки",
			tables: newUsers(),
			keys: map[string][]ForeignKey{
				"users": {
					{Table: "users", Column: "email", ForeignTable: "emails", ForeignColumn: "email", KeyName: "fk_email"},
					{Table: "users", Column: "id", ForeignTable: "accounts", ForeignColumn: "id", KeyName: "fk_id"},
				},
			},
			want: map[string]*Table{
				"users": {
					Name: "users",
					Columns: []Column{
						{Name: "id", DataType: "integer"},
						{Name: "email", DataType: "character varying"},
					},
					ForeignKeys: []ForeignKey{
						{Table: "users", Column: "email", ForeignTable: "emails", ForeignColumn: "email", KeyName: "fk_email"},
						{Table: "users", Column: "id", ForeignTable: "accounts", ForeignColumn: "id", KeyName: "fk_id"},
					},
				},
			},
		},
		{
			name:   "ключи с другой таблицы",
			tables: newUsers(),
			keys: map[string][]ForeignKey{
				"accounts": {
					{Table: "accounts", Column: "email", ForeignTable: "emails", ForeignColumn: "email", KeyName: "fk_email"},
					{Table: "accounts", Column: "id", ForeignTable: "users", ForeignColumn: "id", KeyName: "fk_id"},
				},
			},
			want: newUsers(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attachForeignKeys(tt.tables, tt.keys)
			if !reflect.DeepEqual(tt.tables, tt.want) {
				t.Errorf("attachForeignKeys() = %#v, want %#v", tt.tables, tt.want)
			}
		})
	}
}
