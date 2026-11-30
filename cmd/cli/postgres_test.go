package main

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("ARCHIVIEW_TEST_DSN")
	if dsn == "" {
		t.Skip("ARCHIVIEW_TEST_DSN РЅРµ Р·Р°РґР°РЅ")
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	return pool
}

func createTestTables(t *testing.T, pool *pgxpool.Pool, drop, ddl string) {
	t.Helper()

	ctx := context.Background()
	if _, err := pool.Exec(ctx, drop); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, drop)
	})

	if _, err := pool.Exec(ctx, ddl); err != nil {
		t.Fatal(err)
	}
}

func TestLoadSchemaCompositeForeignKey(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)

	createTestTables(t, pool,
		`DROP TABLE IF EXISTS order_items, stock`,
		`CREATE TABLE stock (
			order_id   int,
			product_id int,
			PRIMARY KEY (order_id, product_id)
		);
		CREATE TABLE order_items (
			order_id   int,
			product_id int,
			FOREIGN KEY (order_id, product_id) REFERENCES stock (order_id, product_id)
		);`)

	tables, err := loadSchema(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	orderItems, found := tables["order_items"]
	if !found {
		t.Fatal("С‚Р°Р±Р»РёС†Р° order_items РЅРµ РЅР°Р№РґРµРЅР°")
	}

	want := []ForeignKey{{
		KeyName:        "order_items_order_id_product_id_fkey",
		Table:          "order_items",
		Columns:        []string{"order_id", "product_id"},
		ForeignTable:   "stock",
		ForeignColumns: []string{"order_id", "product_id"},
	}}
	if !reflect.DeepEqual(orderItems.ForeignKeys, want) {
		t.Errorf("ForeignKeys = %#v, want %#v", orderItems.ForeignKeys, want)
	}
}

func TestGetAllColumnsNullable(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)

	createTestTables(t, pool,
		`DROP TABLE IF EXISTS nullable_columns`,
		`CREATE TABLE nullable_columns (
			id     int NOT NULL,
			note   text,
			amount numeric(10,2)
		);`)

	columns, err := getAllColumns(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}

	got := make(map[string]bool)
	for _, column := range columns {
		if column.Table == "nullable_columns" {
			got[column.Name] = column.IsNullable
		}
	}

	want := map[string]bool{
		"id":     false,
		"note":   true,
		"amount": true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("nullable РїРѕ РєРѕР»РѕРЅРєР°Рј = %v, want %v", got, want)
	}
}

func TestLoadSchemaKeys(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)

	createTestTables(t, pool,
		`DROP TABLE IF EXISTS keyed_columns`,
		`CREATE TABLE keyed_columns (
			a int,
			b int,
			c text,
			PRIMARY KEY (a, b),
			CONSTRAINT uq_ac UNIQUE (a, c),
			CONSTRAINT uq_c UNIQUE (c)
		);`)

	tables, err := loadSchema(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	table, found := tables["keyed_columns"]
	if !found {
		t.Fatal("С‚Р°Р±Р»РёС†Р° keyed_columns РЅРµ РЅР°Р№РґРµРЅР°")
	}

	if want := []string{"a", "b"}; !reflect.DeepEqual(table.PrimaryKey, want) {
		t.Errorf("PrimaryKey = %v, want %v", table.PrimaryKey, want)
	}

	want := [][]string{{"a", "c"}, {"c"}}
	if !reflect.DeepEqual(table.UniqueKeys, want) {
		t.Errorf("UniqueKeys = %v, want %v", table.UniqueKeys, want)
	}
}
