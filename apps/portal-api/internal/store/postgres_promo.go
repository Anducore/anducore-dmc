package store

import (
	"context"
	"database/sql"
)

const promoKeyColumns = `id, code_hash, label, product_code, unit_quantity, grant_days, redeem_by, max_uses, use_count, revoked_at, reason, created_by, created_at`

func scanPromoKey(row interface{ Scan(...any) error }) (PromoKey, error) {
	var key PromoKey
	err := row.Scan(&key.ID, &key.CodeHash, &key.Label, &key.ProductCode, &key.UnitQuantity, &key.GrantDays, &key.RedeemBy, &key.MaxUses, &key.UseCount, &key.RevokedAt, &key.Reason, &key.CreatedBy, &key.CreatedAt)
	return key, translateErr(err)
}

func scanPromoKeys(rows *sql.Rows) ([]PromoKey, error) {
	items := make([]PromoKey, 0)
	for rows.Next() {
		key, err := scanPromoKey(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, key)
	}
	return items, rows.Err()
}

const promoRedemptionColumns = `id, key_id, account_id, installation_id, product_code, capacity, redeemed_at, expires_at, revoked_at`

func scanPromoRedemptions(rows *sql.Rows) ([]PromoRedemption, error) {
	items := make([]PromoRedemption, 0)
	for rows.Next() {
		var redemption PromoRedemption
		if err := rows.Scan(&redemption.ID, &redemption.KeyID, &redemption.AccountID, &redemption.InstallationID, &redemption.ProductCode, &redemption.Capacity, &redemption.RedeemedAt, &redemption.ExpiresAt, &redemption.RevokedAt); err != nil {
			return nil, err
		}
		items = append(items, redemption)
	}
	return items, rows.Err()
}

func (p *Postgres) CreatePromoKey(ctx context.Context, key PromoKey) error {
	_, err := p.db.ExecContext(ctx, `INSERT INTO promotional_keys (`+promoKeyColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		key.ID, key.CodeHash, key.Label, key.ProductCode, key.UnitQuantity, key.GrantDays, key.RedeemBy, key.MaxUses, key.UseCount, key.RevokedAt, key.Reason, key.CreatedBy, key.CreatedAt)
	return translateErr(err)
}

func (p *Postgres) GetPromoKeyByHash(ctx context.Context, codeHash string) (PromoKey, error) {
	return scanPromoKey(p.db.QueryRowContext(ctx, `SELECT `+promoKeyColumns+` FROM promotional_keys WHERE code_hash=$1 LIMIT 1`, codeHash))
}

func (p *Postgres) GetPromoKeyByID(ctx context.Context, id string) (PromoKey, error) {
	return scanPromoKey(p.db.QueryRowContext(ctx, `SELECT `+promoKeyColumns+` FROM promotional_keys WHERE id=$1`, id))
}

func (p *Postgres) ListPromoKeys(ctx context.Context, limit int64) ([]PromoKey, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+promoKeyColumns+` FROM promotional_keys ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPromoKeys(rows)
}

func (p *Postgres) RevokePromoKey(ctx context.Context, id string, now int64) error {
	result, err := p.db.ExecContext(ctx, `UPDATE promotional_keys SET revoked_at=$2 WHERE id=$1 AND revoked_at IS NULL AND use_count<max_uses`, id, now)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}
	var exists int64
	if err := p.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM promotional_keys WHERE id=$1`, id).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return ErrNotFound
	}
	return ErrConflict
}

func (p *Postgres) RedeemPromoKey(ctx context.Context, params RedeemPromoKeyParams) (PromoKey, PromoRedemption, error) {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return PromoKey{}, PromoRedemption{}, err
	}
	defer func() { _ = tx.Rollback() }()

	key, err := scanPromoKey(tx.QueryRowContext(ctx, `SELECT `+promoKeyColumns+` FROM promotional_keys WHERE code_hash=$1 FOR UPDATE`, params.CodeHash))
	if err != nil {
		return PromoKey{}, PromoRedemption{}, err
	}
	if key.RevokedAt.Valid || key.RedeemBy <= params.Now || key.UseCount >= key.MaxUses {
		return PromoKey{}, PromoRedemption{}, ErrCodeExhausted
	}

	var installationOK int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM installations WHERE id=$1 AND account_id=$2 AND status='active' AND revoked_at IS NULL`, params.InstallationID, params.AccountID).Scan(&installationOK); err != nil {
		return PromoKey{}, PromoRedemption{}, err
	}
	if installationOK == 0 {
		return PromoKey{}, PromoRedemption{}, ErrConflict
	}

	redemption := PromoRedemption{
		ID:             params.RedemptionID,
		KeyID:          key.ID,
		AccountID:      params.AccountID,
		InstallationID: params.InstallationID,
		ProductCode:    key.ProductCode,
		Capacity:       params.Capacity,
		RedeemedAt:     params.Now,
		ExpiresAt:      params.ExpiresAt,
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO promotional_redemptions (`+promoRedemptionColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		redemption.ID, redemption.KeyID, redemption.AccountID, redemption.InstallationID, redemption.ProductCode, redemption.Capacity, redemption.RedeemedAt, redemption.ExpiresAt, redemption.RevokedAt); err != nil {
		return PromoKey{}, PromoRedemption{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE promotional_keys SET use_count=use_count+1 WHERE id=$1`, key.ID); err != nil {
		return PromoKey{}, PromoRedemption{}, err
	}
	if err := tx.Commit(); err != nil {
		return PromoKey{}, PromoRedemption{}, err
	}
	key.UseCount++
	return key, redemption, nil
}

func (p *Postgres) ListAccountPromoRedemptions(ctx context.Context, accountID string, limit int64) ([]PromoRedemption, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+promoRedemptionColumns+` FROM promotional_redemptions WHERE account_id=$1 ORDER BY redeemed_at DESC LIMIT $2`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPromoRedemptions(rows)
}

func (p *Postgres) ListInstallationPromoGrants(ctx context.Context, installationID string, now int64) ([]PromoRedemption, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+promoRedemptionColumns+` FROM promotional_redemptions WHERE installation_id=$1 AND revoked_at IS NULL AND expires_at>$2 ORDER BY redeemed_at DESC`, installationID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPromoRedemptions(rows)
}
