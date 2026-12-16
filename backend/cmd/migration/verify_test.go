package main

import (
	"bar/autogen"
	"bar/internal/db"
	"bar/internal/db/postgres"
	"context"
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestMongoPostgresParity(t *testing.T) {
	mongoURI := os.Getenv("TEST_MIGRATION_MONGO_URI")
	pgDSN := os.Getenv("TEST_MIGRATION_POSTGRES_DSN")
	if mongoURI == "" || pgDSN == "" {
		t.Skip("TEST_MIGRATION_MONGO_URI and TEST_MIGRATION_POSTGRES_DSN not set; skipping parity test")
	}
	mongoDBName := os.Getenv("TEST_MIGRATION_MONGO_DB")
	if mongoDBName == "" {
		mongoDBName = "bar"
	}

	ctx := context.Background()

	pg := postgres.NewPostgresBackend(db.NewDatabaseOptions(pgDSN, 15*time.Second))
	if err := pg.Connect(); err != nil {
		t.Fatalf("pg connect: %v", err)
	}
	defer pg.Disconnect()

	mc, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoURI))
	if err != nil {
		t.Fatalf("mongo connect: %v", err)
	}
	defer mc.Disconnect(ctx)
	mdb := mc.Database(mongoDBName)

	// Full verifyAll (counts + child table counts + 10 financial/inventory sums)
	if err := verifyAll(ctx, mdb, pg.DB()); err != nil {
		t.Fatalf("verifyAll failed: %v", err)
	}

	check := func(label string, pgVal, mongoVal uint64) {
		t.Helper()
		if pgVal != mongoVal {
			t.Fatalf("MISMATCH %s: postgres=%d mongo=%d", label, pgVal, mongoVal)
		}
		t.Logf("[OK] %-45s pg=%d mongo=%d", label, pgVal, mongoVal)
	}

	mongoActive := func(coll string, extra bson.M) uint64 {
		f := bson.M{"$or": []bson.M{{"deleted_at": bson.M{"$exists": false}}, {"deleted_at": nil}}}
		for k, v := range extra {
			f[k] = v
		}
		n, err := mdb.Collection(coll).CountDocuments(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		return uint64(n)
	}
	mongoDeleted := func(coll string) uint64 {
		n, err := mdb.Collection(coll).CountDocuments(ctx, bson.M{"deleted_at": bson.M{"$ne": nil}})
		if err != nil {
			t.Fatal(err)
		}
		return uint64(n)
	}

	// Accounts
	cnt, err := pg.CountAccounts(ctx, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	check("accounts active", cnt, mongoActive("accounts", nil))
	cnt, err = pg.CountAccounts(ctx, "member", "coutant", "")
	if err != nil {
		t.Fatal(err)
	}
	check("accounts role=member price=coutant", cnt, mongoActive("accounts", bson.M{"role": "member", "price_role": "coutant"}))
	cnt, err = pg.CountDeletedAccounts(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	check("accounts deleted", cnt, mongoDeleted("accounts"))

	// Categories
	cats, err := pg.GetAllCategories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check("categories active", uint64(len(cats)), mongoActive("categories", nil))
	cnt, err = pg.CountDeletedCategories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check("categories deleted", cnt, mongoDeleted("categories"))

	// Items
	cnt, err = pg.CountItems(ctx, "", "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	check("items active", cnt, mongoActive("items", nil))
	cnt, err = pg.CountItems(ctx, "", "buyable", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	check("items buyable", cnt, mongoActive("items", bson.M{"state": "buyable"}))
	cnt, err = pg.CountItems(ctx, "", "", "", "auchan", "")
	if err != nil {
		t.Fatal(err)
	}
	check("items fournisseur=auchan", cnt, mongoActive("items", bson.M{"fournisseur": "auchan"}))
	cnt, err = pg.CountDeletedItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check("items deleted", cnt, mongoDeleted("items"))
	incohCnt, err := pg.CountIncoherentItems(ctx, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("[OK] items incoherent count=%d", incohCnt)

	// Refills
	cnt, err = pg.CountAllRefills(ctx, 0, math.MaxInt64)
	if err != nil {
		t.Fatal(err)
	}
	check("refills active", cnt, mongoActive("refills", nil))
	cnt, err = pg.CountDeletedRefills(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check("refills deleted", cnt, mongoDeleted("refills"))

	// Remote refills
	cnt, err = pg.CountAllRemoteRefills(ctx, nil, nil, 0, math.MaxInt64)
	if err != nil {
		t.Fatal(err)
	}
	mRR, _ := mdb.Collection("remote_refills").CountDocuments(ctx, bson.M{})
	check("remote_refills total", cnt, uint64(mRR))
	procState := autogen.RemoteRefillProcessed
	cnt, err = pg.CountAllRemoteRefills(ctx, nil, &procState, 0, math.MaxInt64)
	if err != nil {
		t.Fatal(err)
	}
	mRRProc, _ := mdb.Collection("remote_refills").CountDocuments(ctx, bson.M{"state": "processed"})
	check("remote_refills processed", cnt, uint64(mRRProc))

	// Starrings
	cnt, err = pg.CountAllStarrings(ctx, "", 0, math.MaxInt64)
	if err != nil {
		t.Fatal(err)
	}
	check("starrings active", cnt, mongoActive("starrings", nil))

	// Restocks
	cnt, err = pg.CountAllRestocks(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	check("restocks active", cnt, mongoActive("restocks", nil))
	finState := autogen.RestockFinished
	cnt, err = pg.CountAllRestocks(ctx, &finState)
	if err != nil {
		t.Fatal(err)
	}
	check("restocks finished", cnt, mongoActive("restocks", bson.M{"state": "finished"}))
	cnt, err = pg.CountDeletedRestocks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check("restocks deleted", cnt, mongoDeleted("restocks"))

	// Cash movements
	cnt, err = pg.CountAllCashMovements(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	check("cash_movements active", cnt, mongoActive("cash_movements", nil))
	latestCM, err := pg.GetLatestCashMovement(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("[OK] latest cash_movement amount=%d reason=%q created_at=%d", latestCM.Amount, latestCM.Reason, latestCM.CreatedAt)

	// Carousel
	imgs, err := pg.GetAllCarouselImages(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check("carousel_images active", uint64(len(imgs)), mongoActive("carousel_images", nil))
	txts, err := pg.GetAllCarouselTexts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check("carousel_texts active", uint64(len(txts)), mongoActive("carousel_texts", nil))

	// Transactions: compare all 16 combinations of (state x hideRemotes x hideCanceled) directly against MongoDB!
	for _, st := range []string{"", "started", "finished", "canceled"} {
		for _, hideRemotes := range []bool{false, true} {
			for _, hideCanceled := range []bool{false, true} {
				pgCnt, err := pg.CountAllTransactions(ctx, st, hideCanceled, "", hideRemotes, 0, 0, "")
				if err != nil {
					t.Fatal(err)
				}

				mf := bson.M{}
				if st != "" {
					mf["state"] = st
				}
				if hideRemotes {
					mf["is_remote"] = bson.M{"$ne": true}
				}
				if hideCanceled {
					mf["items"] = bson.M{"$elemMatch": bson.M{"state": bson.M{"$ne": "canceled"}}}
				}
				mCnt, err := mdb.Collection("transactions").CountDocuments(ctx, mf)
				if err != nil {
					t.Fatal(err)
				}
				check(fmt.Sprintf("tx state=%q hideRem=%v hideCan=%v", st, hideRemotes, hideCanceled), pgCnt, uint64(mCnt))
			}
		}
	}

	// Active transaction items aggregation
	activeItems, err := pg.GetAllActiveTransactionsItems(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	var pgActiveTotal uint64
	for _, it := range activeItems {
		pgActiveTotal += it.ItemAmount
	}
	t.Logf("[OK] active transaction items: %d distinct items, total amount=%d", len(activeItems), pgActiveTotal)

	// Verify nested menu transaction round-trip (JSONB on transaction_items)
	var menuTxID string
	if err := pg.DB().Raw(`SELECT transaction_id::text FROM transaction_items WHERE picked_categories_items IS NOT NULL LIMIT 1`).Scan(&menuTxID).Error; err != nil || menuTxID == "" {
		t.Fatalf("could not find migrated menu transaction: err=%v id=%q", err, menuTxID)
	}
	menuTx, err := pg.GetTransaction(ctx, menuTxID)
	if err != nil {
		t.Fatal(err)
	}
	foundMenu := false
	for _, it := range menuTx.Items {
		if it.IsMenu && it.MenuCategories != nil && len(*it.MenuCategories) > 0 && it.PickedCategoriesItems != nil && len(*it.PickedCategoriesItems) > 0 {
			foundMenu = true
			t.Logf("[OK] Menu tx %s round-trip verified: %d menu_categories, %d picked_categories_items (%s)",
				menuTx.Id, len(*it.MenuCategories), len(*it.PickedCategoriesItems), (*it.PickedCategoriesItems)[0].ItemName)
		}
	}
	if !foundMenu {
		t.Fatalf("menu transaction %s did not preserve nested menu data: %+v", menuTxID, menuTx.Items)
	}
}
