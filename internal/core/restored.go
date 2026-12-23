package core

import (
	"context"
	"database/sql"

	"github.com/agentic-incubator/rolly/internal/meta"
)

// Cut says what CutAccess switched off.
type Cut struct {
	Tokens     int  // agent tokens that still worked
	RemoteApps int  // connected chat apps
	RemoteDoor bool // the remote door was on
}

// CutAccess takes away everything that lets anything but the owner in: every agent token, every
// connected chat app and the remote door. It is for a restored backup, which would otherwise bring
// back access the owner had removed since the backup was made. It all happens or none of it does.
func (s *Service) CutAccess(ctx context.Context) (Cut, error) {
	var cut Cut
	now := s.nowMS()
	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		st, err := loadRemote(ctx, tx)
		if err != nil {
			return err
		}
		cut.RemoteDoor = st.On
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM remote_grant WHERE ended_at IS NULL`).Scan(&cut.RemoteApps); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE token SET revoked_at = ? WHERE revoked_at IS NULL`, now)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		cut.Tokens = int(n)
		if _, err := tx.ExecContext(ctx, `UPDATE setting SET value = '0' WHERE key = ?`, meta.SettingRemoteOn); err != nil {
			return err
		}
		return endAllRemote(ctx, tx, now, "A backup was restored.")
	})
	return cut, err
}
