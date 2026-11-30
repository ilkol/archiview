package main

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGetTablesListCompositeForeignKey(t *testing.T) {
	dsn := os.Getenv("ARCHIVIEW_TEST_DSN")
	if dsn == "" {
		t.Skip("ARCHIVIEW_TEST_DSN не задан")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	const drop = `DROP TABLE IF EXISTS order_items, stock`
	if _, err := pool.Exec(ctx, drop); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, drop)
	})

	_, err = pool.Exec(ctx, `
	CREATE TABLE stock (
		order_id   int,
		product_id int,
		PRIMARY KEY (order_id, product_id)
	);
	CREATE TABLE order_items (
		order_id   int,
		product_id int,
		FOREIGN KEY (order_id, product_id) REFERENCES stock (order_id, product_id)
	);`)
	if err != nil {
		t.Fatal(err)
	}

	tables, err := getTablesList(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	orderItems, found := tables["order_items"]
	if !found {
		t.Fatal("таблица order_items не найдена")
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
