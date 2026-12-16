package main

import (
	"bar/autogen"
	"bar/internal/db"
	"bar/internal/db/postgres"
	"bar/internal/models"
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"github.com/sirupsen/logrus"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// MongoDB BSON decoding wrappers (kept strictly inside cmd/migration so the
// main server binary has zero MongoDB/BSON dependencies).
type (
	mongoAccount struct {
		autogen.Account `bson:",inline"`
		CreatedAt       int64 `bson:"created_at"`
	}
	mongoCategory struct {
		autogen.Category `bson:",inline"`
		CreatedAt        int64 `bson:"created_at"`
	}
	mongoItem struct {
		autogen.Item `bson:",inline"`
		CreatedAt    int64 `bson:"created_at"`
	}
	mongoCarouselImage struct {
		autogen.CarouselImage `bson:",inline"`
		CreatedAt             int64 `bson:"created_at"`
	}
	mongoCarouselText struct {
		autogen.CarouselText `bson:",inline"`
		CreatedAt            int64 `bson:"created_at"`
	}
	mongoCashMovement struct {
		autogen.CashMovement `bson:",inline"`
	}
	mongoRefill struct {
		autogen.Refill `bson:",inline"`
		CreatedAt      int64 `bson:"created_at"`
	}
	mongoRemoteRefill struct {
		autogen.RemoteRefill `bson:",inline"`
	}
	mongoStarring struct {
		autogen.Starring `bson:",inline"`
	}
	mongoTransaction struct {
		autogen.Transaction `bson:",inline"`
	}
	mongoRestock struct {
		autogen.Restock `bson:",inline"`
	}
)

type configFlags struct {
	mongoURI    string
	mongoDB     string
	postgresDSN string
	batchSize   int
	truncate    bool
	verify      bool
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	_ = godotenv.Load()
	logrus.SetFormatter(&logrus.TextFormatter{FullTimestamp: true})

	var cfg configFlags
	flag.StringVar(&cfg.mongoURI, "mongo-uri", envOr("BAR_MONGO_URI", "mongodb://127.0.0.1:27017"), "Source MongoDB connection URI")
	flag.StringVar(&cfg.mongoDB, "mongo-db", envOr("BAR_MONGO_DB", "bar"), "Source MongoDB database name")
	flag.StringVar(&cfg.postgresDSN, "postgres-dsn", envOr("BAR_POSTGRES_DSN", "postgres://bar:bar@127.0.0.1:5432/bar?sslmode=disable"), "Target PostgreSQL DSN")
	flag.IntVar(&cfg.batchSize, "batch-size", 500, "Batch size for PostgreSQL inserts")
	flag.BoolVar(&cfg.truncate, "truncate", false, "Truncate target PostgreSQL tables before migrating")
	flag.BoolVar(&cfg.verify, "verify", true, "Run post-migration count and checksum verification")
	flag.Parse()

	if cfg.batchSize <= 0 {
		logrus.Fatal("--batch-size must be positive")
	}

	ctx := context.Background()
	start := time.Now()

	logrus.Infof("Connecting to MongoDB (%s / db=%s)...", cfg.mongoURI, cfg.mongoDB)
	mongoClient, err := mongo.Connect(ctx, options.Client().ApplyURI(cfg.mongoURI))
	if err != nil {
		logrus.Fatalf("Failed to connect to MongoDB: %v", err)
	}
	defer mongoClient.Disconnect(ctx)
	if err := mongoClient.Ping(ctx, nil); err != nil {
		logrus.Fatalf("Failed to ping MongoDB: %v", err)
	}
	mdb := mongoClient.Database(cfg.mongoDB)

	logrus.Info("Connecting to PostgreSQL and running schema migrations...")
	pgOpts := db.NewDatabaseOptions(cfg.postgresDSN, 60*time.Second)
	pgBackend := postgres.NewPostgresBackend(pgOpts)
	if err := pgBackend.Connect(); err != nil {
		logrus.Fatalf("Failed to connect to PostgreSQL: %v", err)
	}
	defer pgBackend.Disconnect()

	gdb := pgBackend.DB()

	if cfg.truncate {
		logrus.Warn("Truncating all target PostgreSQL tables...")
		if err := truncateAll(gdb); err != nil {
			logrus.Fatalf("Failed to truncate PostgreSQL tables: %v", err)
		}
	}

	if err := migrateAll(ctx, mdb, gdb, cfg.batchSize); err != nil {
		logrus.Fatalf("Migration failed: %v", err)
	}

	logrus.Infof("Migration completed in %s.", time.Since(start).Round(time.Millisecond))

	if cfg.verify {
		logrus.Info("Running post-migration verification against MongoDB...")
		if err := verifyAll(ctx, mdb, gdb); err != nil {
			logrus.Fatalf("Verification failed: %v", err)
		}
		logrus.Info("ALL post-migration verification checks PASSED!")
	}
}

func truncateAll(gdb *gorm.DB) error {
	tables := []string{
		"transaction_items",
		"transactions",
		"restock_items",
		"restocks",
		"remote_refills",
		"refills",
		"starrings",
		"cash_movements",
		"items",
		"categories",
		"carousel_images",
		"carousel_texts",
		"accounts",
	}
	for _, t := range tables {
		if err := gdb.Exec(fmt.Sprintf("TRUNCATE TABLE %s RESTART IDENTITY CASCADE", t)).Error; err != nil {
			return fmt.Errorf("truncate %s: %w", t, err)
		}
	}
	return nil
}

func migrateAll(ctx context.Context, mdb *mongo.Database, gdb *gorm.DB, batchSize int) error {
	steps := []struct {
		name string
		fn   func(context.Context, *mongo.Database, *gorm.DB, int) (int, error)
	}{
		{"accounts", migrateAccounts},
		{"categories", migrateCategories},
		{"items", migrateItems},
		{"carousel_images", migrateCarouselImages},
		{"carousel_texts", migrateCarouselTexts},
		{"cash_movements", migrateCashMovements},
		{"refills", migrateRefills},
		{"remote_refills", migrateRemoteRefills},
		{"starrings", migrateStarrings},
		{"restocks", migrateRestocks},
		{"transactions", migrateTransactions},
	}

	for _, step := range steps {
		t0 := time.Now()
		n, err := step.fn(ctx, mdb, gdb, batchSize)
		if err != nil {
			return fmt.Errorf("migrate %s: %w", step.name, err)
		}
		logrus.Infof("Migrated %-16s %7d records in %s", step.name+":", n, time.Since(t0).Round(time.Millisecond))
	}
	return nil
}

func insertSimpleBatch[T any](gdb *gorm.DB, batch []T) error {
	if len(batch) == 0 {
		return nil
	}
	return gdb.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoNothing: true,
	}).Create(&batch).Error
}

func loadExistingIDs(gdb *gorm.DB, table string) (map[uuid.UUID]struct{}, error) {
	var ids []uuid.UUID
	if err := gdb.Table(table).Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	set := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		set[id] = struct{}{}
	}
	return set, nil
}

func migrateSimpleCollection[M any, P any](
	ctx context.Context,
	mdb *mongo.Database,
	gdb *gorm.DB,
	collName string,
	batchSize int,
	convert func(*M) (P, error),
) (int, error) {
	cursor, err := mdb.Collection(collName).Find(ctx, bson.M{})
	if err != nil {
		return 0, err
	}
	defer cursor.Close(ctx)

	batch := make([]P, 0, batchSize)
	total := 0

	for cursor.Next(ctx) {
		var doc M
		if err := cursor.Decode(&doc); err != nil {
			return total, fmt.Errorf("decode %s doc #%d: %w", collName, total, err)
		}
		rec, err := convert(&doc)
		if err != nil {
			return total, fmt.Errorf("convert %s doc #%d: %w", collName, total, err)
		}
		batch = append(batch, rec)
		total++

		if len(batch) >= batchSize {
			if err := insertSimpleBatch(gdb, batch); err != nil {
				return total, err
			}
			batch = batch[:0]
		}
	}
	if err := cursor.Err(); err != nil {
		return total, err
	}
	if err := insertSimpleBatch(gdb, batch); err != nil {
		return total, err
	}
	return total, nil
}

func migrateAccounts(ctx context.Context, mdb *mongo.Database, gdb *gorm.DB, batchSize int) (int, error) {
	return migrateSimpleCollection(ctx, mdb, gdb, "accounts", batchSize, func(doc *mongoAccount) (postgres.AccountModel, error) {
		return postgres.AccountFromDomain(&models.Account{
			Account:   doc.Account,
			CreatedAt: doc.CreatedAt,
		}), nil
	})
}

func migrateCategories(ctx context.Context, mdb *mongo.Database, gdb *gorm.DB, batchSize int) (int, error) {
	return migrateSimpleCollection(ctx, mdb, gdb, "categories", batchSize, func(doc *mongoCategory) (postgres.CategoryModel, error) {
		return postgres.CategoryFromDomain(&models.Category{
			Category:  doc.Category,
			CreatedAt: doc.CreatedAt,
		}), nil
	})
}

func migrateItems(ctx context.Context, mdb *mongo.Database, gdb *gorm.DB, batchSize int) (int, error) {
	return migrateSimpleCollection(ctx, mdb, gdb, "items", batchSize, func(doc *mongoItem) (postgres.ItemModel, error) {
		return postgres.ItemFromDomain(&models.Item{
			Item:      doc.Item,
			CreatedAt: doc.CreatedAt,
		}), nil
	})
}

func migrateCarouselImages(ctx context.Context, mdb *mongo.Database, gdb *gorm.DB, batchSize int) (int, error) {
	return migrateSimpleCollection(ctx, mdb, gdb, "carousel_images", batchSize, func(doc *mongoCarouselImage) (postgres.CarouselImageModel, error) {
		return postgres.CarouselImageFromDomain(&models.CarouselImage{
			CarouselImage: doc.CarouselImage,
			CreatedAt:     doc.CreatedAt,
		}), nil
	})
}

func migrateCarouselTexts(ctx context.Context, mdb *mongo.Database, gdb *gorm.DB, batchSize int) (int, error) {
	return migrateSimpleCollection(ctx, mdb, gdb, "carousel_texts", batchSize, func(doc *mongoCarouselText) (postgres.CarouselTextModel, error) {
		return postgres.CarouselTextFromDomain(&models.CarouselText{
			CarouselText: doc.CarouselText,
			CreatedAt:    doc.CreatedAt,
		}), nil
	})
}

func migrateCashMovements(ctx context.Context, mdb *mongo.Database, gdb *gorm.DB, batchSize int) (int, error) {
	return migrateSimpleCollection(ctx, mdb, gdb, "cash_movements", batchSize, func(doc *mongoCashMovement) (postgres.CashMovementModel, error) {
		return postgres.CashMovementFromDomain(&models.CashMovement{
			CashMovement: doc.CashMovement,
		}), nil
	})
}

func migrateRefills(ctx context.Context, mdb *mongo.Database, gdb *gorm.DB, batchSize int) (int, error) {
	return migrateSimpleCollection(ctx, mdb, gdb, "refills", batchSize, func(doc *mongoRefill) (postgres.RefillModel, error) {
		return postgres.RefillFromDomain(&models.Refill{
			Refill:    doc.Refill,
			CreatedAt: doc.CreatedAt,
		}), nil
	})
}

func migrateRemoteRefills(ctx context.Context, mdb *mongo.Database, gdb *gorm.DB, batchSize int) (int, error) {
	return migrateSimpleCollection(ctx, mdb, gdb, "remote_refills", batchSize, func(doc *mongoRemoteRefill) (postgres.RemoteRefillModel, error) {
		return postgres.RemoteRefillFromDomain(&models.RemoteRefill{
			RemoteRefill: doc.RemoteRefill,
		}), nil
	})
}

func migrateStarrings(ctx context.Context, mdb *mongo.Database, gdb *gorm.DB, batchSize int) (int, error) {
	return migrateSimpleCollection(ctx, mdb, gdb, "starrings", batchSize, func(doc *mongoStarring) (postgres.StarringModel, error) {
		return postgres.StarringFromDomain(&models.Starring{
			Starring: doc.Starring,
		}), nil
	})
}

func migrateRestocks(ctx context.Context, mdb *mongo.Database, gdb *gorm.DB, batchSize int) (int, error) {
	existing, err := loadExistingIDs(gdb, "restocks")
	if err != nil {
		return 0, err
	}

	cursor, err := mdb.Collection("restocks").Find(ctx, bson.M{})
	if err != nil {
		return 0, err
	}
	defer cursor.Close(ctx)

	parents := make([]postgres.RestockModel, 0, batchSize)
	children := make([]postgres.RestockItemModel, 0, batchSize*8)
	total := 0

	flush := func() error {
		if len(parents) == 0 {
			return nil
		}
		err := gdb.Transaction(func(tx *gorm.DB) error {
			if err := tx.Omit(clause.Associations).Create(&parents).Error; err != nil {
				return err
			}
			if len(children) > 0 {
				if err := tx.CreateInBatches(&children, batchSize).Error; err != nil {
					return err
				}
			}
			return nil
		})
		parents = parents[:0]
		children = children[:0]
		return err
	}

	for cursor.Next(ctx) {
		var doc mongoRestock
		if err := cursor.Decode(&doc); err != nil {
			return total, fmt.Errorf("decode restock #%d: %w", total, err)
		}
		total++
		if _, ok := existing[doc.Id]; ok {
			continue
		}
		existing[doc.Id] = struct{}{}

		rec := postgres.RestockFromDomain(&models.Restock{Restock: doc.Restock})
		children = append(children, rec.Items...)
		rec.Items = nil
		parents = append(parents, rec)

		if len(parents) >= batchSize {
			if err := flush(); err != nil {
				return total, err
			}
		}
	}
	if err := cursor.Err(); err != nil {
		return total, err
	}
	if err := flush(); err != nil {
		return total, err
	}
	return total, nil
}

func migrateTransactions(ctx context.Context, mdb *mongo.Database, gdb *gorm.DB, batchSize int) (int, error) {
	existing, err := loadExistingIDs(gdb, "transactions")
	if err != nil {
		return 0, err
	}

	cursor, err := mdb.Collection("transactions").Find(ctx, bson.M{})
	if err != nil {
		return 0, err
	}
	defer cursor.Close(ctx)

	parents := make([]postgres.TransactionModel, 0, batchSize)
	children := make([]postgres.TransactionItemModel, 0, batchSize*2)
	total := 0

	flush := func() error {
		if len(parents) == 0 {
			return nil
		}
		err := gdb.Transaction(func(tx *gorm.DB) error {
			if err := tx.Omit(clause.Associations).Create(&parents).Error; err != nil {
				return err
			}
			if len(children) > 0 {
				if err := tx.CreateInBatches(&children, batchSize).Error; err != nil {
					return err
				}
			}
			return nil
		})
		parents = parents[:0]
		children = children[:0]
		return err
	}

	for cursor.Next(ctx) {
		var doc mongoTransaction
		if err := cursor.Decode(&doc); err != nil {
			return total, fmt.Errorf("decode transaction #%d: %w", total, err)
		}
		total++
		if _, ok := existing[doc.Id]; ok {
			continue
		}
		existing[doc.Id] = struct{}{}

		rec, err := postgres.TransactionFromDomain(&models.Transaction{Transaction: doc.Transaction})
		if err != nil {
			return total, fmt.Errorf("convert transaction %s: %w", doc.Id, err)
		}
		children = append(children, rec.Items...)
		rec.Items = nil
		parents = append(parents, rec)

		if len(parents) >= batchSize {
			if err := flush(); err != nil {
				return total, err
			}
		}
	}
	if err := cursor.Err(); err != nil {
		return total, err
	}
	if err := flush(); err != nil {
		return total, err
	}
	return total, nil
}

func verifyAll(ctx context.Context, mdb *mongo.Database, gdb *gorm.DB) error {
	collections := []string{
		"accounts",
		"categories",
		"items",
		"carousel_images",
		"carousel_texts",
		"cash_movements",
		"refills",
		"remote_refills",
		"starrings",
		"restocks",
		"transactions",
	}

	for _, name := range collections {
		mCount, err := mdb.Collection(name).CountDocuments(ctx, bson.M{})
		if err != nil {
			return fmt.Errorf("mongo count %s: %w", name, err)
		}
		var pgCount int64
		if err := gdb.Table(name).Count(&pgCount).Error; err != nil {
			return fmt.Errorf("postgres count %s: %w", name, err)
		}
		if mCount != pgCount {
			return fmt.Errorf("count mismatch for %s: mongo=%d postgres=%d", name, mCount, pgCount)
		}
		logrus.Infof("  [OK] %-18s count = %d", name, pgCount)
	}

	// Verify normalized child table counts
	if err := verifyChildCount(ctx, mdb, gdb, "transactions", "transaction_items"); err != nil {
		return err
	}
	if err := verifyChildCount(ctx, mdb, gdb, "restocks", "restock_items"); err != nil {
		return err
	}

	// Verify key financial & inventory aggregates match exactly
	sumChecks := []struct {
		coll    string
		mField  string
		pgTable string
		pgCol   string
	}{
		{"accounts", "balance", "accounts", "balance"},
		{"accounts", "points", "accounts", "points"},
		{"refills", "amount", "refills", "amount"},
		{"remote_refills", "amount", "remote_refills", "amount"},
		{"starrings", "amount", "starrings", "amount"},
		{"cash_movements", "amount", "cash_movements", "amount"},
		{"transactions", "total_cost", "transactions", "total_cost"},
		{"restocks", "total_cost_ht", "restocks", "total_cost_ht"},
		{"restocks", "total_cost_ttc", "restocks", "total_cost_ttc"},
		{"items", "amount_left", "items", "amount_left"},
	}

	for _, chk := range sumChecks {
		mSum, err := mongoSumInt64(ctx, mdb, chk.coll, chk.mField)
		if err != nil {
			return fmt.Errorf("mongo sum %s.%s: %w", chk.coll, chk.mField, err)
		}
		var pgSum int64
		if err := gdb.Raw(fmt.Sprintf("SELECT COALESCE(SUM(%s), 0)::bigint FROM %s", chk.pgCol, chk.pgTable)).Scan(&pgSum).Error; err != nil {
			return fmt.Errorf("postgres sum %s.%s: %w", chk.pgTable, chk.pgCol, err)
		}
		if mSum != pgSum {
			return fmt.Errorf("sum mismatch for %s.%s: mongo=%d postgres=%d", chk.coll, chk.mField, mSum, pgSum)
		}
		logrus.Infof("  [OK] %-26s sum = %d", chk.coll+"."+chk.mField, pgSum)
	}

	return nil
}

func verifyChildCount(ctx context.Context, mdb *mongo.Database, gdb *gorm.DB, mongoColl, pgTable string) error {
	pipeline := mongo.Pipeline{
		{{Key: "$project", Value: bson.M{"n": bson.M{"$cond": bson.A{bson.M{"$isArray": "$items"}, bson.M{"$size": "$items"}, 0}}}}},
		{{Key: "$group", Value: bson.M{"_id": nil, "total": bson.M{"$sum": "$n"}}}},
	}
	cur, err := mdb.Collection(mongoColl).Aggregate(ctx, pipeline)
	if err != nil {
		return err
	}
	defer cur.Close(ctx)

	var res []struct {
		Total int64 `bson:"total"`
	}
	if err := cur.All(ctx, &res); err != nil {
		return err
	}
	var mCount int64
	if len(res) > 0 {
		mCount = res[0].Total
	}

	var pgCount int64
	if err := gdb.Table(pgTable).Count(&pgCount).Error; err != nil {
		return err
	}
	if mCount != pgCount {
		return fmt.Errorf("child count mismatch for %s: mongo=%d postgres=%d", pgTable, mCount, pgCount)
	}
	logrus.Infof("  [OK] %-18s count = %d", pgTable, pgCount)
	return nil
}

func mongoSumInt64(ctx context.Context, mdb *mongo.Database, coll, field string) (int64, error) {
	pipeline := mongo.Pipeline{
		{{Key: "$group", Value: bson.M{"_id": nil, "total": bson.M{"$sum": "$" + field}}}},
	}
	cur, err := mdb.Collection(coll).Aggregate(ctx, pipeline)
	if err != nil {
		return 0, err
	}
	defer cur.Close(ctx)

	var res []struct {
		Total int64 `bson:"total"`
	}
	if err := cur.All(ctx, &res); err != nil {
		return 0, err
	}
	if len(res) == 0 {
		return 0, nil
	}
	return res[0].Total, nil
}
