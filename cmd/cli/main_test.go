package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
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
			name: "признак nullable сохраняется",
			columns: []TableColumn{
				{Table: "users", Column: Column{Name: "id", DataType: "integer"}},
				{Table: "users", Column: Column{Name: "email", DataType: "character varying", IsNullable: true}},
			},
			want: map[string]*Table{
				"users": {
					Name: "users",
					Columns: []Column{
						{Name: "id", DataType: "integer"},
						{Name: "email", DataType: "character varying", IsNullable: true},
					},
				},
			},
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
			name:   "простые существующие колонки",
			tables: newUsers(),
			keys: map[string][]ForeignKey{
				"users": {
					{Table: "users", Columns: []string{"id"}, ForeignTable: "accounts", ForeignColumns: []string{"id"}, KeyName: "fk_id"},
					{Table: "users", Columns: []string{"email"}, ForeignTable: "emails", ForeignColumns: []string{"email"}, KeyName: "fk_email"},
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
						{Table: "users", Columns: []string{"email"}, ForeignTable: "emails", ForeignColumns: []string{"email"}, KeyName: "fk_email"},
						{Table: "users", Columns: []string{"id"}, ForeignTable: "accounts", ForeignColumns: []string{"id"}, KeyName: "fk_id"},
					},
				},
			},
		},
		{
			name:   "ключи с другой таблицы",
			tables: newUsers(),
			keys: map[string][]ForeignKey{
				"accounts": {
					{Table: "accounts", Columns: []string{"email"}, ForeignTable: "emails", ForeignColumns: []string{"email"}, KeyName: "fk_email"},
					{Table: "accounts", Columns: []string{"id"}, ForeignTable: "users", ForeignColumns: []string{"id"}, KeyName: "fk_id"},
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

func TestNormalizeDataType(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "пустой ввод",
			input: "",
			want:  "",
		},
		{
			name:  "тип без пробелов",
			input: "int",
			want:  "int",
		},
		{
			name:  "character varying",
			input: "character varying",
			want:  "varchar",
		},
		{
			name:  "timestamp with time zone",
			input: "timestamp with time zone",
			want:  "timestamptz",
		},
		{
			name:  "неизвестный тип с одним пробелом",
			input: "big int",
			want:  "big_int",
		},
		{
			name:  "неизвестный тип с несколькими пробелами",
			input: "extra mega big int",
			want:  "extra_mega_big_int",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if normalizeDataType(tt.input) != tt.want {
				t.Errorf("normalizeDataType() = %s, want %s", tt.input, tt.want)
			}
		})
	}
}

var update = flag.Bool("update", false, "перезаписать golden-файлы")

func TestPrintMermaidGolden(t *testing.T) {
	var buf bytes.Buffer
	if err := printMermaid(&buf, newUsers()); err != nil {
		t.Fatal(err)
	}

	golden := filepath.Join("testdata", "users.mmd")
	if *update {
		if err := os.MkdirAll("testdata", 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, buf.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if buf.String() != string(want) {
		t.Errorf("вывод отличается от %s", golden)
	}
}

func TestPrintMermaid(t *testing.T) {
	tests := []struct {
		name   string
		tables map[string]*Table
		want   string
	}{
		{
			name:   "пустая схема",
			tables: nil,
			want:   "erDiagram\n",
		},
		{
			name:   "одна таблица, типы нормализуются",
			tables: newUsers(),
			want: "erDiagram\n" +
				"\tusers {\n" +
				"\t\tinteger id\n" +
				"\t\tvarchar email\n" +
				"\t}\n",
		},
		{
			name: "таблицы выводятся по имени",
			tables: map[string]*Table{
				"users":    {Name: "users", Columns: []Column{{Name: "id", DataType: "integer"}}},
				"accounts": {Name: "accounts", Columns: []Column{{Name: "id", DataType: "integer"}}},
			},
			want: "erDiagram\n" +
				"\taccounts {\n" +
				"\t\tinteger id\n" +
				"\t}\n" +
				"\tusers {\n" +
				"\t\tinteger id\n" +
				"\t}\n",
		},
		{
			name: "связь выводится перед дочерней таблицей",
			tables: map[string]*Table{
				"users": {Name: "users", Columns: []Column{{Name: "id", DataType: "integer"}}},
				"orders": {
					Name: "orders",
					Columns: []Column{
						{Name: "id", DataType: "integer"},
						{Name: "user_id", DataType: "integer"},
					},
					ForeignKeys: []ForeignKey{
						{KeyName: "fk_orders_user", Table: "orders", Columns: []string{"user_id"}, ForeignTable: "users", ForeignColumns: []string{"id"}},
					},
				},
			},
			want: "erDiagram\n" +
				"\tusers ||--o{ orders : refs\n" +
				"\torders {\n" +
				"\t\tinteger id\n" +
				"\t\tinteger user_id\n" +
				"\t}\n" +
				"\tusers {\n" +
				"\t\tinteger id\n" +
				"\t}\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// порядок обхода map случайный, поэтому проверяем несколько запусков
			for i := 0; i < 50; i++ {
				var buf bytes.Buffer
				if err := printMermaid(&buf, tt.tables); err != nil {
					t.Fatal(err)
				}
				if buf.String() != tt.want {
					t.Fatalf("запуск %d: вывод\n%s\nожидалось\n%s", i, buf.String(), tt.want)
				}
			}
		})
	}
}
