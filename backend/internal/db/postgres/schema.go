package postgres

import "fmt"

// Migrate runs GORM AutoMigrate for all tables, then creates PostgreSQL-specific
// partial unique indexes, composite indexes, and the account change notification trigger.
func (b *Backend) Migrate() error {
	if err := b.db.AutoMigrate(
		&AccountModel{},
		&CategoryModel{},
		&ItemModel{},
		&CarouselImageModel{},
		&CarouselTextModel{},
		&CashMovementModel{},
		&RefillModel{},
		&RemoteRefillModel{},
		&StarringModel{},
		&TransactionModel{},
		&TransactionItemModel{},
		&RestockModel{},
		&RestockItemModel{},
	); err != nil {
		return fmt.Errorf("auto-migrate: %w", err)
	}

	ddl := []string{
		// Accounts indexes & unique constraints
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_accounts_card_id_unique ON accounts (card_id) WHERE card_id IS NOT NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_accounts_google_id_unique ON accounts (google_id) WHERE google_id IS NOT NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_accounts_email_address_unique ON accounts (email_address)`,
		`CREATE INDEX IF NOT EXISTS idx_accounts_created_at ON accounts (created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_accounts_deleted_at ON accounts (deleted_at)`,
		`CREATE INDEX IF NOT EXISTS idx_accounts_role_price_role ON accounts (role, price_role) WHERE deleted_at IS NULL`,

		// Categories indexes
		`CREATE INDEX IF NOT EXISTS idx_categories_position ON categories (position) WHERE deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_categories_created_at ON categories (created_at)`,

		// Items indexes
		`CREATE INDEX IF NOT EXISTS idx_items_category_id ON items (category_id) WHERE deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_items_state ON items (state) WHERE deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_items_fournisseur ON items (fournisseur) WHERE deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_items_ref_bundle ON items (ref_bundle) WHERE deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_items_created_at ON items (created_at)`,

		// Carousel indexes
		`CREATE INDEX IF NOT EXISTS idx_carousel_images_created_at ON carousel_images (created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_carousel_texts_created_at ON carousel_texts (created_at)`,

		// Cash movements indexes
		`CREATE INDEX IF NOT EXISTS idx_cash_movements_created_at_desc ON cash_movements (created_at DESC)`,

		// Refills indexes
		`CREATE INDEX IF NOT EXISTS idx_refills_account_issued_created ON refills (account_id, issued_at, created_at DESC) WHERE deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_refills_issued_created ON refills (issued_at, created_at DESC) WHERE deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_refills_created_at_desc ON refills (created_at DESC)`,

		// Remote refills indexes
		`CREATE INDEX IF NOT EXISTS idx_remote_refills_account_checkout ON remote_refills (account_id, checkout_intent_id)`,
		`CREATE INDEX IF NOT EXISTS idx_remote_refills_account_state ON remote_refills (account_id, state)`,
		`CREATE INDEX IF NOT EXISTS idx_remote_refills_state_created_desc ON remote_refills (state, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_remote_refills_created_at_desc ON remote_refills (created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_remote_refills_order_id ON remote_refills (order_id) WHERE order_id IS NOT NULL`,

		// Starrings indexes
		`CREATE INDEX IF NOT EXISTS idx_starrings_account_issued_desc ON starrings (account_id, issued_at DESC) WHERE deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_starrings_issued_desc ON starrings (issued_at DESC) WHERE deleted_at IS NULL`,

		// Transactions indexes (including compound state + newest-first index)
		`CREATE INDEX IF NOT EXISTS idx_transactions_state_created_desc ON transactions (state, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_transactions_created_at_desc ON transactions (created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_transactions_account_created_desc ON transactions (account_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_transactions_deleted_at ON transactions (deleted_at)`,

		// Transaction items indexes
		`CREATE INDEX IF NOT EXISTS idx_transaction_items_tx_pos ON transaction_items (transaction_id, position)`,
		`CREATE INDEX IF NOT EXISTS idx_transaction_items_item_state_tx ON transaction_items (item_id, state, transaction_id)`,
		`CREATE INDEX IF NOT EXISTS idx_transaction_items_state_tx ON transaction_items (state, transaction_id)`,

		// Restocks & restock items indexes
		`CREATE INDEX IF NOT EXISTS idx_restocks_created_at_desc ON restocks (created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_restocks_state_created_desc ON restocks (state, created_at DESC) WHERE deleted_at IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_restocks_created_by_desc ON restocks (created_by, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_restock_items_restock_pos ON restock_items (restock_id, position)`,
		`CREATE INDEX IF NOT EXISTS idx_restock_items_item_id ON restock_items (item_id)`,

		// Account change LISTEN/NOTIFY trigger for GET /account/watch
		`CREATE OR REPLACE FUNCTION notify_account_change() RETURNS trigger AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN
		PERFORM pg_notify('account_changes', OLD.id::text);
		RETURN OLD;
	ELSE
		PERFORM pg_notify('account_changes', NEW.id::text);
		RETURN NEW;
	END IF;
END;
$$ LANGUAGE plpgsql`,
		`DROP TRIGGER IF EXISTS accounts_notify_change ON accounts`,
		`CREATE TRIGGER accounts_notify_change
AFTER INSERT OR UPDATE OR DELETE ON accounts
FOR EACH ROW EXECUTE FUNCTION notify_account_change()`,
	}

	for _, stmt := range ddl {
		if err := b.db.Exec(stmt).Error; err != nil {
			return fmt.Errorf("exec ddl %q: %w", stmt, err)
		}
	}

	return nil
}
