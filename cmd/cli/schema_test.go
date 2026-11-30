package main

import (
	"reflect"
	"testing"
)

func TestBuildTables(t *testing.T) {
	tests := []struct {
		name    string
		columns []TableColumn
		want    Schema
	}{
		{
			name:    "пустой ввод",
			columns: nil,
			want:    Schema{},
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
			want: Schema{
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
			want: Schema{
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

func newUsers() Schema {
	return Schema{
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
		tables Schema
		keys   map[string][]ForeignKey
		want   Schema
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
			want: Schema{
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

func TestGroupKeys(t *testing.T) {
	tests := []struct {
		name string
		rows []keyRow
		want map[string][]Key
	}{
		{
			name: "пустой ввод",
			rows: nil,
			want: map[string][]Key{},
		},
		{
			name: "один ключ из одной колонки",
			rows: []keyRow{
				{KeyName: "users_pkey", Table: "users", Column: "id"},
			},
			want: map[string][]Key{
				"users": {
					{KeyName: "users_pkey", Table: "users", Columns: []string{"id"}},
				},
			},
		},
		{
			name: "составной ключ сохраняет порядок колонок",
			rows: []keyRow{
				{KeyName: "order_items_pkey", Table: "order_items", Column: "order_id"},
				{KeyName: "order_items_pkey", Table: "order_items", Column: "product_id"},
			},
			want: map[string][]Key{
				"order_items": {
					{KeyName: "order_items_pkey", Table: "order_items", Columns: []string{"order_id", "product_id"}},
				},
			},
		},
		{
			name: "два ключа одной таблицы",
			rows: []keyRow{
				{KeyName: "users_pkey", Table: "users", Column: "id"},
				{KeyName: "users_email_key", Table: "users", Column: "email"},
			},
			want: map[string][]Key{
				"users": {
					{KeyName: "users_pkey", Table: "users", Columns: []string{"id"}},
					{KeyName: "users_email_key", Table: "users", Columns: []string{"email"}},
				},
			},
		},
		{
			name: "одинаковые имена ключей в разных таблицах",
			rows: []keyRow{
				{KeyName: "fk_id", Table: "orders", Column: "user_id"},
				{KeyName: "fk_id", Table: "notes", Column: "order_id"},
			},
			want: map[string][]Key{
				"orders": {
					{KeyName: "fk_id", Table: "orders", Columns: []string{"user_id"}},
				},
				"notes": {
					{KeyName: "fk_id", Table: "notes", Columns: []string{"order_id"}},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := groupKeys(tt.rows)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("groupKeys() = %#v, want %#v", got, tt.want)
			}
		})
	}
}
