package core

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/agentic-incubator/rolly/internal/pagerules"
)

// Access tokens are how an agent proves who it is (ADR-003). The owner makes one per agent in the
// admin screens, picks what it may do, and can revoke it. rolly keeps only a fingerprint of the
// secret, so nothing in the database can be used to connect.

// What a token may do.
const (
	ScopeRead  = "read"  // look people up
	ScopeWrite = "write" // look people up, and make the everyday changes agents are allowed
)

// TokenPrefix starts every token secret, so one is easy to recognise (and to find in a leak scan).
const TokenPrefix = "rolly_"

const (
	actTokenCreate = "token.create"
	actTokenRevoke = "token.revoke"
)

// Token is an access token as the owner sees it. The secret is not part of it.
type Token struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Scope      string `json:"scope"`
	CreatedAt  int64  `json:"created_at"`
	LastUsedAt int64  `json:"last_used_at,omitempty"`
	RevokedAt  int64  `json:"revoked_at,omitempty"`
}

func tokenHash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func randomText(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// CreateToken makes a token for one agent. It returns the secret, which is shown to the owner once
// and never again: rolly does not keep it.
func (s *Service) CreateToken(ctx context.Context, actor Actor, name, scope string) (Token, string, error) {
	var out Token
	var secret string
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("make a token"); err != nil {
			return err
		}
		name = pagerules.Trim(name)
		if name == "" {
			return fmt.Errorf("%w: give the token a name, such as the agent that will use it", ErrInvalid)
		}
		if len([]rune(name)) > 60 {
			return fmt.Errorf("%w: the name is too long. Keep it under 60 characters", ErrInvalid)
		}
		if scope != ScopeRead && scope != ScopeWrite {
			return fmt.Errorf("%w: pick what the token may do: read, or read and everyday changes", ErrInvalid)
		}
		var clash int
		if err := w.tx.QueryRowContext(w.ctx, `SELECT (SELECT count(*) FROM token WHERE revoked_at IS NULL AND lower(name) = lower(?)) +
			(SELECT count(*) FROM remote_grant WHERE ended_at IS NULL AND lower(name) = lower(?))`, name, name).Scan(&clash); err != nil {
			return err
		}
		if clash > 0 {
			return fmt.Errorf("%w: there is already a working token called %q. The journal tells agents apart by this name", ErrInvalid, name)
		}
		body, err := randomText(32) // 256 bits: far too many to guess
		if err != nil {
			return err
		}
		id, err := w.freshID("tok", func(id string) (bool, error) {
			var n int
			err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM token WHERE id = ?`, id).Scan(&n)
			return n > 0, err
		})
		if err != nil {
			return err
		}
		secret = TokenPrefix + body
		out = Token{ID: id, Name: name, Scope: scope, CreatedAt: w.now}
		if _, err := w.tx.ExecContext(w.ctx, `INSERT INTO token (id, name, hash, scope, created_at) VALUES (?, ?, ?, ?, ?)`,
			out.ID, out.Name, tokenHash(secret), out.Scope, out.CreatedAt); err != nil {
			return err
		}
		_, err = w.journal("", actTokenCreate, changeDetail{Field: out.ID, After: rawJSON(map[string]string{"name": name, "scope": scope})})
		return err
	})
	if err != nil {
		return Token{}, "", err
	}
	return out, secret, nil
}

const rowColumns = `id, name, scope, created_at, coalesce(last_used_at, 0), coalesce(revoked_at, 0)`

func scanToken(row interface{ Scan(...any) error }) (Token, error) {
	var t Token
	err := row.Scan(&t.ID, &t.Name, &t.Scope, &t.CreatedAt, &t.LastUsedAt, &t.RevokedAt)
	return t, err
}

// Tokens lists every token, working ones first, newest first.
func (s *Service) Tokens(ctx context.Context) ([]Token, error) {
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT `+rowColumns+` FROM token ORDER BY revoked_at IS NOT NULL, created_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Token{}
	for rows.Next() {
		t, err := scanToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// RevokeToken stops a token working, at once and for good. The row stays: the journal points at it.
func (s *Service) RevokeToken(ctx context.Context, actor Actor, id string) error {
	return s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("revoke a token"); err != nil {
			return err
		}
		t, err := scanToken(w.tx.QueryRowContext(w.ctx, `SELECT `+rowColumns+` FROM token WHERE id = ?`, id))
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: there is no token %q", ErrNotFound, id)
		}
		if err != nil {
			return err
		}
		if t.RevokedAt != 0 {
			return nil
		}
		if _, err := w.tx.ExecContext(w.ctx, `UPDATE token SET revoked_at = ? WHERE id = ?`, w.now, id); err != nil {
			return err
		}
		_, err = w.journal("", actTokenRevoke, changeDetail{Field: id, After: rawJSON(map[string]string{"name": t.Name})})
		return err
	})
}

// How long, in milliseconds, before a token's "last used" time is written again. Without this every
// lookup an agent makes would also be a write.
const lastUsedEvery = 60_000

// TokenActor works out who a secret belongs to. A secret rolly does not know, or one that was
// revoked, gets the same answer, so a caller learns nothing by trying. The door for agents (build
// step 6) calls this on every request.
func (s *Service) TokenActor(ctx context.Context, secret string) (Actor, error) {
	refused := fmt.Errorf("%w: that token does not work. Make a new one in rolly's admin screens", ErrNotAllowed)
	if !strings.HasPrefix(secret, TokenPrefix) || len(secret) > 200 {
		return Actor{}, refused
	}
	t, err := scanToken(s.db.Reader().QueryRowContext(ctx, `SELECT `+rowColumns+` FROM token WHERE hash = ?`, tokenHash(secret)))
	if errors.Is(err, sql.ErrNoRows) {
		return Actor{}, refused
	}
	if err != nil {
		return Actor{}, err
	}
	if t.RevokedAt != 0 {
		return Actor{}, refused
	}
	if now := s.nowMS(); now-t.LastUsedAt >= lastUsedEvery {
		err := s.db.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE token SET last_used_at = ? WHERE id = ? AND revoked_at IS NULL`, now, t.ID)
			return err
		})
		if err != nil {
			return Actor{}, err
		}
	}
	return Agent(t.Name, t.ID, t.Scope == ScopeRead), nil
}
