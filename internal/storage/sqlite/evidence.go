package sqlite

import (
	"alece/internal/identity"
	"alece/internal/imports"
	"context"
	"encoding/hex"
)

type Evidence struct {
	Hash, Account, Event string
	Row                  imports.Row
}

func (r *MovementsRepository) Match(ctx context.Context, token, p string, v Evidence, unlink bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return err
	}
	if err = authorize(ctx, tx, token, p, identity.Edit); err != nil {
		return err
	}
	row := v.Row
	if unlink {
		_, err = tx.ExecContext(ctx, "DELETE FROM statement_evidence WHERE profile_id=? AND evidence_id=? AND event_id=?", p, row.EvidenceID, v.Event)
	} else {
		if _, err = hex.DecodeString(v.Hash); err != nil || len(v.Hash) != 64 || row.RecordNumber < 1 || row.EvidenceID != imports.EvidenceID(v.Hash, row.RecordNumber) || row.Amount == 0 || row.Description == "" {
			return imports.ErrInvalidPreview
		}
		var ok bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ledger_events e JOIN ledger_postings l ON l.profile_id=e.profile_id AND l.event_id=e.id
WHERE e.profile_id=? AND e.id=? AND e.effective_date=? AND e.sealed=1 AND l.account_id=? AND (CASE WHEN l.side='debit' THEN l.amount_cents ELSE -l.amount_cents END)=?)`, p, v.Event, row.EffectiveDate, v.Account, row.Amount).Scan(&ok)
		if err != nil || !ok {
			return imports.ErrInvalidPreview
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO statement_evidence(profile_id,evidence_id,file_hash,record_number,account_id,event_id,description,amount_cents,effective_date,author_id) VALUES(?,?,?,?,?,?,?,?,?,?)`, p, row.EvidenceID, v.Hash, row.RecordNumber, v.Account, v.Event, row.Description, row.Amount, row.EffectiveDate, actor.ID)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (r *MovementsRepository) Evidence(ctx context.Context, t, p, m string) ([]Evidence, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, t, p, identity.View); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT evidence_id,event_id,account_id,description,amount_cents,effective_date,file_hash,record_number FROM statement_evidence WHERE profile_id=? AND substr(effective_date,1,7)=?", p, m)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Evidence{}
	for rows.Next() {
		var v Evidence
		s := &v.Row
		if err = rows.Scan(&s.EvidenceID, &v.Event, &v.Account, &s.Description, &s.Amount, &s.EffectiveDate, &v.Hash, &s.RecordNumber); err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	return result, rows.Err()
}
