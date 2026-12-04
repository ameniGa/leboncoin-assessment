package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	_ "github.com/jackc/pgx/v5/stdlib"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

const adColumns = `id, title, price_cents, photo_url, user_id::text, created_at`

// DAO is a PostgreSQL-backed ad store.
type DAO struct {
	db *sql.DB
	// tx is set when the DAO is scoped to a transaction opened by WithTx.
	tx *sql.Tx
}

// queryRunner is the subset of *sql.DB and *sql.Tx the queries need.
type queryRunner interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// New opens a connection pool to the given DSN and checks that the database is reachable. The caller is responsible for calling Close.
func New(ctx context.Context, dsn string) (*DAO, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("unable to open database: %w", err)
	}

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()

		return nil, fmt.Errorf("unable to reach database: %w", err)
	}

	return &DAO{db: db}, nil
}

// Close releases the connection pool.
func (d *DAO) Close() error {
	if err := d.db.Close(); err != nil {
		return fmt.Errorf("unable to close database: %w", err)
	}

	return nil
}

// runner returns the transaction the DAO is scoped to, or the connection pool.
func (d *DAO) runner() queryRunner {
	if d.tx != nil {
		return d.tx
	}

	return d.db
}

// Begin opens a transaction. Every call made on the returned Tx is part of it, and the caller must end it with Commit or Rollback.
func (d *DAO) Begin(ctx context.Context) (adsdao.Tx, error) {
	if d.tx != nil {
		return nil, errors.New("unable to open a nested transaction")
	}

	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("unable to begin transaction: %w", err)
	}

	return &DAO{db: d.db, tx: tx}, nil
}

// Commit applies every change made through the transaction.
func (d *DAO) Commit() error {
	if d.tx == nil {
		return errors.New("unable to commit outside a transaction")
	}

	if err := d.tx.Commit(); err != nil {
		return fmt.Errorf("unable to commit transaction: %w", err)
	}

	return nil
}

// Rollback discards every change made through the transaction. Calling it on an already committed transaction does nothing, so `defer func() { _ = tx.Rollback() }()` is a safe guard.
func (d *DAO) Rollback() error {
	if d.tx == nil {
		return errors.New("unable to roll back outside a transaction")
	}

	if err := d.tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		return fmt.Errorf("unable to roll back transaction: %w", err)
	}

	return nil
}

// SearchAds returns all ads matching the filters with pagination.
func (d *DAO) SearchAds(ctx context.Context, req adsdao.SearchAdsRequest) ([]domain.Ad, error) {
	const query = `
		SELECT ` + adColumns + `
		FROM ads
		WHERE deleted_at IS NULL
		  AND ($1 = '' OR user_id = NULLIF($1, '')::uuid)
		  AND ($2 = 0 OR price_cents >= $2)
		  AND ($3 = 0 OR price_cents <= $3)
		  AND ($4 = '' OR title ILIKE '%' || $4 || '%')
		  AND ($5 = 0 OR id < $5)
		ORDER BY id DESC
		LIMIT $6`

	rows, err := d.runner().QueryContext(ctx, query,
		string(req.OwnerID),
		req.MinPriceCents,
		req.MaxPriceCents,
		req.Title,
		int64(req.AfterID),
		req.Limit,
	)
	if err != nil {
		return nil, fmt.Errorf("unable to search ads: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var ads []domain.Ad
	for rows.Next() {
		var ad domain.Ad
		if err := rows.Scan(&ad.ID, &ad.Title, &ad.Price, &ad.PhotoURL, &ad.UserID, &ad.CreatedAt); err != nil {
			return nil, fmt.Errorf("unable to scan ad: %w", err)
		}

		ads = append(ads, ad)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("unable to read ads: %w", err)
	}

	return ads, nil
}

// GetAdByID returns a single ad, or dao.ErrNotFound.
func (d *DAO) GetAdByID(ctx context.Context, id domain.AdID) (domain.Ad, error) {
	const query = `SELECT ` + adColumns + ` FROM ads WHERE id = $1 AND deleted_at IS NULL`

	ad, err := scanAd(d.runner().QueryRowContext(ctx, query, int64(id)))
	if err != nil {
		return domain.Ad{}, fmt.Errorf("unable to get ad: %w", err)
	}

	return ad, nil
}

// CreateAd inserts an ad and returns its generated identifier.
func (d *DAO) CreateAd(ctx context.Context, req adsdao.CreateAdRequest) (domain.AdID, error) {
	const query = `
		INSERT INTO ads (title, price_cents, photo_url, user_id, imported)
		VALUES ($1, $2, $3, $4::uuid, $5)
		RETURNING id`

	var id domain.AdID
	err := d.runner().QueryRowContext(ctx, query, req.Title, req.PriceCents, req.PhotoURL, string(req.OwnerID), req.Imported).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return 0, fmt.Errorf("unable to create ad: %w", adsdao.ErrUnknownOwner)
		}

		return 0, fmt.Errorf("unable to create ad: %w", err)
	}

	return id, nil
}

// DeleteAd soft deletes a single ad, or returns dao.ErrNotFound.
func (d *DAO) DeleteAd(ctx context.Context, id domain.AdID) error {
	const query = `UPDATE ads SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`

	res, err := d.runner().ExecContext(ctx, query, int64(id))
	if err != nil {
		return fmt.Errorf("unable to delete ad: %w", err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("unable to delete ad: %w", err)
	}

	if affected == 0 {
		return fmt.Errorf("unable to delete ad: %w", adsdao.ErrNotFound)
	}

	return nil
}

// CreateImport records the ads created by a bulk import, or returns dao.ErrImportExists when the owner already used the key.
func (d *DAO) CreateImport(ctx context.Context, ownerID domain.UserID, idempotencyKey string, adIDs []domain.AdID) error {
	const query = `INSERT INTO ad_imports (user_id, idempotency_key, ad_ids) VALUES ($1::uuid, $2, $3)`

	ids := make([]int64, len(adIDs))
	for i, id := range adIDs {
		ids[i] = int64(id)
	}

	if _, err := d.runner().ExecContext(ctx, query, string(ownerID), idempotencyKey, ids); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fmt.Errorf("unable to create import: %w", adsdao.ErrImportExists)
		}

		return fmt.Errorf("unable to create import: %w", err)
	}

	return nil
}

// GetImportAdIDs returns the identifiers of the ads created by a recorded import, or dao.ErrNotFound.
func (d *DAO) GetImportAdIDs(ctx context.Context, ownerID domain.UserID, idempotencyKey string) ([]domain.AdID, error) {
	const query = `SELECT ad_ids FROM ad_imports WHERE user_id = $1::uuid AND idempotency_key = $2`

	var ids []int64
	err := d.runner().QueryRowContext(ctx, query, string(ownerID), idempotencyKey).Scan(pgtype.NewMap().SQLScanner(&ids))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("unable to get import: %w", adsdao.ErrNotFound)
		}

		return nil, fmt.Errorf("unable to get import: %w", err)
	}

	adIDs := make([]domain.AdID, len(ids))
	for i, id := range ids {
		adIDs[i] = domain.AdID(id)
	}

	return adIDs, nil
}

// ListAdsTimes returns when the owner created each ad since the given time, excluding imported ads.
func (d *DAO) ListAdsTimes(ctx context.Context, ownerID domain.UserID, since time.Time, limit int) ([]time.Time, error) {
	const query = `
	SELECT created_at
	FROM ads
	WHERE user_id = $1::uuid
	  AND created_at > $2
	  AND NOT imported
	ORDER BY created_at DESC
	LIMIT $3`

	rows, err := d.runner().QueryContext(ctx, query, string(ownerID), since, limit)
	if err != nil {
		return nil, fmt.Errorf("unable to list ads times: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var times []time.Time
	for rows.Next() {
		var createdAt time.Time
		if err := rows.Scan(&createdAt); err != nil {
			return nil, fmt.Errorf("unable to scan ads time: %w", err)
		}

		times = append(times, createdAt)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("unable to read ads times: %w", err)
	}

	return times, nil
}

// LockOwner takes a transaction-level advisory lock keyed on the owner: concurrent transactions locking the same owner wait for each other, and the lock is released on commit or rollback..
func (d *DAO) LockOwner(ctx context.Context, ownerID domain.UserID) error {
	if d.tx == nil {
		return errors.New("unable to lock owner outside a transaction")
	}

	if _, err := d.tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, string(ownerID)); err != nil {
		return fmt.Errorf("unable to lock owner: %w", err)
	}

	return nil
}

func scanAd(row *sql.Row) (domain.Ad, error) {
	var ad domain.Ad
	if err := row.Scan(&ad.ID, &ad.Title, &ad.Price, &ad.PhotoURL, &ad.UserID, &ad.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Ad{}, adsdao.ErrNotFound
		}

		return domain.Ad{}, err
	}

	return ad, nil
}
