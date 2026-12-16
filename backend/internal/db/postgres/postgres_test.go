package postgres

import (
	"bar/autogen"
	"bar/internal/db"
	"bar/internal/models"
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestIlikeContainsEscapesWildcards(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"Alice", "%Alice%"},
		{"100%_test\\x", `%100\%\_test\\x%`},
		{"Alice (bar)+", "%Alice (bar)+%"},
	}
	for _, tc := range tests {
		if got := ilikeContains(tc.in); got != tc.want {
			t.Fatalf("ilikeContains(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestJSONBRoundTrip(t *testing.T) {
	cats := []autogen.MenuCategory{
		{Id: uuid.New(), Name: "Boissons", Amount: 1, PictureUri: "/cat/1"},
	}
	j := newJSONBPtr(&cats)
	val, err := j.Value()
	if err != nil {
		t.Fatalf("Value() error: %v", err)
	}
	var decoded JSONB[[]autogen.MenuCategory]
	if err := decoded.Scan(val); err != nil {
		t.Fatalf("Scan() error: %v", err)
	}
	if !decoded.Valid || !reflect.DeepEqual(decoded.Data, cats) {
		t.Fatalf("round-trip mismatch: got %+v, want %+v", decoded.Data, cats)
	}

	var nilJSON JSONB[[]autogen.MenuCategory]
	v, err := nilJSON.Value()
	if err != nil || v != nil {
		t.Fatalf("nil JSONB Value() = (%v, %v), want (nil, nil)", v, err)
	}
	if err := nilJSON.Scan(nil); err != nil || nilJSON.Valid {
		t.Fatalf("nil JSONB Scan(nil) failed: err=%v valid=%v", err, nilJSON.Valid)
	}
}

func TestParseUUIDInvalidReturnsErrNotFound(t *testing.T) {
	if _, err := parseUUID("not-a-uuid"); !errors.Is(err, db.ErrNotFound) {
		t.Fatalf("parseUUID invalid = %v, want db.ErrNotFound", err)
	}
}

func openIntegrationBackend(t *testing.T) *Backend {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN not set; skipping PostgreSQL integration test")
	}
	b := NewPostgresBackend(db.NewDatabaseOptions(dsn, 10*time.Second))
	if err := b.Connect(); err != nil {
		t.Fatalf("Connect() failed: %v", err)
	}
	t.Cleanup(func() {
		_ = b.Disconnect()
	})
	return b
}

func truncateTestTables(t *testing.T, b *Backend) {
	t.Helper()
	tables := []string{
		"transaction_items", "transactions",
		"restock_items", "restocks",
		"remote_refills", "refills",
		"starrings", "cash_movements",
		"items", "categories",
		"carousel_images", "carousel_texts",
		"accounts",
	}
	for _, tbl := range tables {
		if err := b.DB().Exec("TRUNCATE TABLE " + tbl + " RESTART IDENTITY CASCADE").Error; err != nil {
			t.Fatalf("truncate %s: %v", tbl, err)
		}
	}
}

func TestPostgresIntegrationFullCRUDAndQueries(t *testing.T) {
	b := openIntegrationBackend(t)
	truncateTestTables(t, b)
	ctx := context.Background()

	// 1. Verify expected compound index on transactions(state, created_at DESC)
	var idxDef string
	if err := b.DB().Raw(
		`SELECT indexdef FROM pg_indexes WHERE tablename = 'transactions' AND indexname = 'idx_transactions_state_created_desc'`,
	).Scan(&idxDef).Error; err != nil || idxDef == "" {
		t.Fatalf("missing idx_transactions_state_created_desc: err=%v def=%q", err, idxDef)
	}

	// 2. Account CRUD, conflict detection, soft-delete, search, and LISTEN/NOTIFY watcher
	adminID := uuid.New()
	aliceID := uuid.New()
	cardAlice := "CARD-ALICE"
	googleAlice := "GOOGLE-ALICE"
	nickAlice := "Alice (bar)%_+"
	admin := &models.Account{
		Account: autogen.Account{
			Id:           adminID,
			EmailAddress: "admin@example.com",
			FirstName:    "Admin",
			LastName:     "User",
			Role:         autogen.AccountSuperAdmin,
			PriceRole:    autogen.AccountPriceCoutant,
			State:        autogen.AccountOK,
		},
	}
	admin.SetPin("1234")
	if err := b.CreateAccount(ctx, admin); err != nil {
		t.Fatalf("CreateAccount(admin): %v", err)
	}

	alice := &models.Account{
		Account: autogen.Account{
			Id:           aliceID,
			Balance:      1500,
			Points:       200,
			CardId:       &cardAlice,
			EmailAddress: "alice.dupont@example.com",
			FirstName:    "Mme ALICE (BAR)%_+",
			LastName:     "Dupont",
			Nickname:     &nickAlice,
			GoogleId:     &googleAlice,
			Role:         autogen.AccountStudent,
			PriceRole:    autogen.AccountPriceCeten,
			State:        autogen.AccountOK,
			Restrictions: []autogen.AccountRestrictions{autogen.AccountRemoteRestricted},
			WantsToStaff: true,
		},
	}
	alice.SetPin("4321")
	if err := b.CreateAccount(ctx, alice); err != nil {
		t.Fatalf("CreateAccount(alice): %v", err)
	}

	// Duplicate email must return db.ErrConflict
	dup := *alice
	dup.Id = uuid.New()
	dup.CardId = nil
	dup.GoogleId = nil
	if err := b.CreateAccount(ctx, &dup); !errors.Is(err, db.ErrConflict) {
		t.Fatalf("duplicate email error = %v, want db.ErrConflict", err)
	}

	// Lookup by card, google, email, and invalid UUID
	if got, err := b.GetAccountByCard(ctx, cardAlice); err != nil || got.Id != aliceID {
		t.Fatalf("GetAccountByCard: got=%+v err=%v", got, err)
	}
	if got, err := b.GetAccountByGoogle(ctx, googleAlice); err != nil || got.Id != aliceID {
		t.Fatalf("GetAccountByGoogle: got=%+v err=%v", got, err)
	}
	if got, err := b.GetAccountByEmail(ctx, "alice.dupont@example.com"); err != nil || got.Id != aliceID {
		t.Fatalf("GetAccountByEmail: got=%+v err=%v", got, err)
	}
	if _, err := b.GetAccount(ctx, "not-a-valid-uuid"); !errors.Is(err, db.ErrNotFound) {
		t.Fatalf("GetAccount(invalid) = %v, want db.ErrNotFound", err)
	}

	// Verify LISTEN/NOTIFY fires when account is updated
	watchCtx, cancelWatch := context.WithCancel(ctx)
	defer cancelWatch()
	notified := make(chan uuid.UUID, 4)
	go func() {
		_ = b.ListenAccountChanges(watchCtx, func(id uuid.UUID) {
			notified <- id
		})
	}()
	time.Sleep(150 * time.Millisecond)

	alice.WantsToStaff = false
	alice.Balance = 1800
	if err := b.UpdateAccount(ctx, alice); err != nil {
		t.Fatalf("UpdateAccount: %v", err)
	}
	select {
	case gotID := <-notified:
		if gotID != aliceID {
			t.Fatalf("LISTEN notified wrong ID: got %s, want %s", gotID, aliceID)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for PostgreSQL LISTEN/NOTIFY account_changes event")
	}
	cancelWatch()

	// Verify boolean false & updated balance persisted
	gotAlice, err := b.GetAccount(ctx, aliceID.String())
	if err != nil || gotAlice.Balance != 1800 || gotAlice.WantsToStaff {
		t.Fatalf("UpdateAccount did not persist zero/false values: %+v err=%v", gotAlice, err)
	}

	// Search accounts with email & special chars
	if cnt, err := b.CountAccounts(ctx, "student", "ceten", "alice.dupont"); err != nil || cnt != 1 {
		t.Fatalf("CountAccounts = (%d, %v), want (1, nil)", cnt, err)
	}
	if cnt, err := b.CountAccounts(ctx, "", "", "Alice barrr"); err != nil || cnt != 0 {
		t.Fatalf("CountAccounts non-matching = (%d, %v), want (0, nil)", cnt, err)
	}

	// Soft-delete & restore account
	if err := b.MarkDeleteAccount(ctx, aliceID.String(), adminID.String()); err != nil {
		t.Fatalf("MarkDeleteAccount: %v", err)
	}
	if _, err := b.GetAccount(ctx, aliceID.String()); !errors.Is(err, db.ErrNotFound) {
		t.Fatalf("GetAccount(deleted) = %v, want db.ErrNotFound", err)
	}
	if cnt, err := b.CountDeletedAccounts(ctx, "dupont"); err != nil || cnt != 1 {
		t.Fatalf("CountDeletedAccounts = (%d, %v), want (1, nil)", cnt, err)
	}
	if err := b.UnMarkDeleteAccount(ctx, aliceID.String()); err != nil {
		t.Fatalf("UnMarkDeleteAccount: %v", err)
	}

	// 3. Categories & Items (including incoherence, sort order, and category soft-delete moving items to uuid.Nil)
	catID := uuid.New()
	cat := &models.Category{
		Category: autogen.Category{Id: catID, Name: "Boissons", Position: 1, PictureUri: "/cat/1"},
	}
	if err := b.CreateCategory(ctx, cat); err != nil {
		t.Fatalf("CreateCategory: %v", err)
	}

	item1ID := uuid.New()
	item2ID := uuid.New()
	fourn := autogen.Auchan
	item1 := &models.Item{
		Item: autogen.Item{
			Id:          item1ID,
			CategoryId:  catID,
			Name:        "Coca Zero",
			State:       autogen.ItemBuyable,
			AmountLeft:  0,
			Fournisseur: &fourn,
			Prices:      autogen.ItemPrices{Ceten: 60, Coutant: 50, Externe: 80, Menu: 60, Privilegies: 55, StaffBar: 55},
		},
	}
	item2 := &models.Item{
		Item: autogen.Item{
			Id:         item2ID,
			CategoryId: catID,
			Name:       "Ice Tea",
			State:      autogen.ItemBuyable,
			AmountLeft: 10,
			Prices:     autogen.ItemPrices{Ceten: 0, Coutant: 50, Externe: 80, Menu: 60, Privilegies: 55, StaffBar: 55}, // incoherent: ceten == 0
		},
	}
	if err := b.CreateItem(ctx, item1); err != nil {
		t.Fatalf("CreateItem(1): %v", err)
	}
	if err := b.CreateItem(ctx, item2); err != nil {
		t.Fatalf("CreateItem(2): %v", err)
	}

	// sort=true puts amount_left > 0 before amount_left == 0
	sortedItems, err := b.GetItems(ctx, catID.String(), 0, 10, string(autogen.ItemBuyable), "", "", "", true)
	if err != nil || len(sortedItems) != 2 || sortedItems[0].Id != item2ID || sortedItems[1].Id != item1ID {
		t.Fatalf("GetItems(sort=true) unexpected order: %+v err=%v", sortedItems, err)
	}

	// Incoherent items with state=buyable must STILL keep incoherence filter (fixing old Mongo bug!)
	incohCount, err := b.CountIncoherentItems(ctx, catID.String(), string(autogen.ItemBuyable), "")
	if err != nil || incohCount != 1 {
		t.Fatalf("CountIncoherentItems(buyable) = (%d, %v), want (1, nil)", incohCount, err)
	}

	// Soft-deleting category moves items to uuid.Nil
	if err := b.MarkDeleteCategory(ctx, catID.String(), adminID.String()); err != nil {
		t.Fatalf("MarkDeleteCategory: %v", err)
	}
	movedItem, err := b.GetItem(ctx, item1ID.String())
	if err != nil || movedItem.CategoryId != uuid.Nil {
		t.Fatalf("item category after category soft-delete = %s (err=%v), want uuid.Nil", movedItem.CategoryId, err)
	}

	// 4. Transactions: complex filters, hide_remotes with NULL, literal substring, item_id + hide_canceled, active items aggregation, UpdateTransaction
	remoteTrue := true
	remoteFalse := false
	tx1 := &models.Transaction{
		Transaction: autogen.Transaction{
			Id:              uuid.New(),
			AccountId:       aliceID.String(),
			AccountName:     "Mme ALICE (BAR)%_+ Dupont",
			AccountNickName: &nickAlice,
			State:           autogen.TransactionStarted,
			TotalCost:       160,
			IsRemote:        nil, // legacy NULL
			CreatedAt:       150,
			Items: []autogen.TransactionItem{
				{ItemId: item1ID, ItemName: "Coca Zero", State: autogen.TransactionItemStarted, ItemAmount: 2, ItemAlreadyDone: 1, UnitCost: 80, TotalCost: 160},
			},
		},
	}
	tx2 := &models.Transaction{
		Transaction: autogen.Transaction{
			Id:          uuid.New(),
			AccountId:   aliceID.String(),
			AccountName: "Alice barrr",
			State:       autogen.TransactionStarted,
			TotalCost:   80,
			IsRemote:    &remoteTrue,
			CreatedAt:   160,
			Items: []autogen.TransactionItem{
				{ItemId: item1ID, ItemName: "Coca Zero", State: autogen.TransactionItemStarted, ItemAmount: 3, ItemAlreadyDone: 0, UnitCost: 80, TotalCost: 240},
			},
		},
	}
	tx3 := &models.Transaction{
		Transaction: autogen.Transaction{
			Id:          uuid.New(),
			AccountId:   aliceID.String(),
			AccountName: "Mme ALICE (BAR)%_+ Dupont",
			State:       autogen.TransactionStarted,
			TotalCost:   0,
			IsRemote:    &remoteFalse,
			CreatedAt:   170,
			Items: []autogen.TransactionItem{
				{ItemId: item1ID, ItemName: "Coca Zero", State: autogen.TransactionItemCanceled, ItemAmount: 1, ItemAlreadyDone: 0, UnitCost: 80, TotalCost: 0},
			},
		},
	}
	for _, tx := range []*models.Transaction{tx1, tx2, tx3} {
		if err := b.CreateTransaction(ctx, tx); err != nil {
			t.Fatalf("CreateTransaction: %v", err)
		}
	}

	// Filter: state=started, hide_canceled=true, name="Alice (bar)%_+", hide_remotes=true, 100..200, item1ID
	// Must match ONLY tx1 (legacy NULL is_remote accepted; tx2 excluded by name & remote; tx3 excluded by hide_canceled)
	foundTxs, err := b.GetAllTransactions(ctx, 0, 30, string(autogen.TransactionStarted), true, "Alice (bar)%_+", true, 100, 200, item1ID.String())
	if err != nil {
		t.Fatalf("GetAllTransactions: %v", err)
	}
	countTxs, err := b.CountAllTransactions(ctx, string(autogen.TransactionStarted), true, "Alice (bar)%_+", true, 100, 200, item1ID.String())
	if err != nil {
		t.Fatalf("CountAllTransactions: %v", err)
	}
	if countTxs != 1 || len(foundTxs) != 1 || foundTxs[0].Id != tx1.Id {
		t.Fatalf("GetAllTransactions/Count mismatch: count=%d len=%d", countTxs, len(foundTxs))
	}

	// Active transaction items aggregation: tx1 (amount 2, done 1) + tx2 (amount 3, done 0); tx3 item is canceled -> total 5, done 1
	activeItems, err := b.GetAllActiveTransactionsItems(ctx, "coca")
	if err != nil || len(activeItems) != 1 || activeItems[0].ItemAmount != 5 || activeItems[0].ItemAlreadyDone != 1 {
		t.Fatalf("GetAllActiveTransactionsItems = (%+v, %v), want amount=5 done=1", activeItems, err)
	}

	// UpdateTransaction modifies child items atomically
	tx1.Items[0].ItemAlreadyDone = 2
	tx1.Items[0].State = autogen.TransactionItemFinished
	tx1.State = autogen.TransactionFinished
	if err := b.UpdateTransaction(ctx, tx1); err != nil {
		t.Fatalf("UpdateTransaction: %v", err)
	}
	reloadedTx, err := b.GetTransaction(ctx, tx1.Id.String())
	if err != nil || reloadedTx.State != autogen.TransactionFinished || len(reloadedTx.Items) != 1 || reloadedTx.Items[0].ItemAlreadyDone != 2 {
		t.Fatalf("UpdateTransaction reload mismatch: %+v err=%v", reloadedTx, err)
	}

	// 5. RemoteRefill atomic state transition
	checkoutID := int32(999111)
	rr := &models.RemoteRefill{
		RemoteRefill: autogen.RemoteRefill{
			Id:               uuid.New(),
			AccountId:        aliceID,
			AccountName:      "Alice",
			Amount:           1000,
			CheckoutIntentId: &checkoutID,
			State:            autogen.RemoteRefillStarted,
		},
	}
	if err := b.CreateRemoteRefill(ctx, rr); err != nil {
		t.Fatalf("CreateRemoteRefill: %v", err)
	}
	rrCopy := *rr
	ok1, err := b.UpdateRemoteRefillStateAtomic(ctx, rr, autogen.RemoteRefillProcessed)
	if err != nil || !ok1 || rr.State != autogen.RemoteRefillProcessed {
		t.Fatalf("first atomic update failed: ok=%v err=%v state=%s", ok1, err, rr.State)
	}
	ok2, err := b.UpdateRemoteRefillStateAtomic(ctx, &rrCopy, autogen.RemoteRefillAbandoned)
	if err != nil || ok2 {
		t.Fatalf("second competing atomic update should have returned false: ok=%v err=%v", ok2, err)
	}

	// 6. CashMovement GetLatestCashMovement on empty and non-empty table
	emptyCM, err := b.GetLatestCashMovement(ctx)
	if err != nil || emptyCM.Amount != 0 {
		t.Fatalf("GetLatestCashMovement(empty) = (%+v, %v), want zero struct", emptyCM, err)
	}
	cm := &models.CashMovement{
		CashMovement: autogen.CashMovement{
			Id:            uuid.New(),
			Amount:        5000,
			OldAmount:     0,
			Reason:        "Initial float",
			CreatedAt:     1000,
			CreatedBy:     adminID,
			CreatedByName: "Admin",
		},
	}
	if err := b.CreateCashMovement(ctx, cm); err != nil {
		t.Fatalf("CreateCashMovement: %v", err)
	}
	latestCM, err := b.GetLatestCashMovement(ctx)
	if err != nil || latestCM.Amount != 5000 {
		t.Fatalf("GetLatestCashMovement = (%+v, %v), want 5000", latestCM, err)
	}

	// 7. ACID rollback verification
	rollbackErr := errors.New("force rollback")
	err = b.WithTransaction(ctx, func(txCtx context.Context) error {
		a, err := b.GetAccount(txCtx, aliceID.String())
		if err != nil {
			return err
		}
		a.Balance = 999999
		if err := b.UpdateAccount(txCtx, a); err != nil {
			return err
		}
		return rollbackErr
	})
	if !errors.Is(err, rollbackErr) {
		t.Fatalf("WithTransaction rollback err = %v, want %v", err, rollbackErr)
	}
	afterRollback, err := b.GetAccount(ctx, aliceID.String())
	if err != nil || afterRollback.Balance != 1800 {
		t.Fatalf("balance after rollback = %d (err=%v), want 1800", afterRollback.Balance, err)
	}
}
