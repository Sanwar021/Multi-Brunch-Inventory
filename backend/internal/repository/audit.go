package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AuditRepository struct {
	pool *pgxpool.Pool
}

func NewAuditRepository(pool *pgxpool.Pool) *AuditRepository {
	return &AuditRepository{pool: pool}
}

type AuditInput struct {
	OrganizationID uuid.UUID
	UserID         *uuid.UUID
	BranchID       *uuid.UUID
	Action         string
	EntityType     string
	EntityID       *uuid.UUID
	DocumentNumber string
	OldValues      any
	NewValues      any
	CorrelationID  string
	IPAddress      string
}

func WriteAuditTx(ctx context.Context, tx pgx.Tx, in AuditInput) error {
	var oldJSON, newJSON []byte
	var err error
	if in.OldValues != nil {
		oldJSON, err = json.Marshal(in.OldValues)
		if err != nil {
			return fmt.Errorf("marshal audit old values: %w", err)
		}
	}
	if in.NewValues != nil {
		newJSON, err = json.Marshal(in.NewValues)
		if err != nil {
			return fmt.Errorf("marshal audit new values: %w", err)
		}
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO audit_logs (
			organization_id, user_id, branch_id, action, entity_type, entity_id,
			document_number, old_values, new_values, correlation_id, ip_address
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`, in.OrganizationID, in.UserID, in.BranchID, in.Action, in.EntityType, in.EntityID,
		in.DocumentNumber, oldJSON, newJSON, in.CorrelationID, in.IPAddress)
	return err
}

func WriteAuditFromAuth(ctx context.Context, tx pgx.Tx, auth *domain.AuthContext, branchID *uuid.UUID, action, entityType string, entityID *uuid.UUID, docNo string, oldVal, newVal any) error {
	var userID *uuid.UUID
	var orgID uuid.UUID
	var corrID, ip string
	if auth != nil {
		uid := auth.UserID
		userID = &uid
		orgID = auth.OrganizationID
		corrID = auth.CorrelationID
		ip = auth.IPAddress
	}
	return WriteAuditTx(ctx, tx, AuditInput{
		OrganizationID: orgID,
		UserID:         userID,
		BranchID:       branchID,
		Action:         action,
		EntityType:     entityType,
		EntityID:       entityID,
		DocumentNumber: docNo,
		OldValues:      oldVal,
		NewValues:      newVal,
		CorrelationID:  corrID,
		IPAddress:      ip,
	})
}

type AuditFilter struct {
	OrganizationID uuid.UUID
	BranchID       *uuid.UUID
	AllowedBranchIDs []uuid.UUID
	AllBranches    bool
	UserID         *uuid.UUID
	EntityType     string
	Action         string
	DateFrom       *time.Time
	DateTo         *time.Time
	Search         string
	Pagination     domain.PaginationParams
}

func (r *AuditRepository) List(ctx context.Context, f AuditFilter) (domain.PageResult[domain.AuditLog], error) {
	f.Pagination.Normalize()
	where := []string{"al.organization_id = $1"}
	args := []any{f.OrganizationID}
	idx := 2

	if !f.AllBranches {
		where = append(where, fmt.Sprintf("(al.branch_id IS NULL OR al.branch_id = ANY($%d))", idx))
		args = append(args, f.AllowedBranchIDs)
		idx++
	}
	if f.BranchID != nil {
		where = append(where, fmt.Sprintf("al.branch_id = $%d", idx))
		args = append(args, *f.BranchID)
		idx++
	}
	if f.UserID != nil {
		where = append(where, fmt.Sprintf("al.user_id = $%d", idx))
		args = append(args, *f.UserID)
		idx++
	}
	if f.EntityType != "" {
		where = append(where, fmt.Sprintf("al.entity_type = $%d", idx))
		args = append(args, f.EntityType)
		idx++
	}
	if f.Action != "" {
		where = append(where, fmt.Sprintf("al.action = $%d", idx))
		args = append(args, f.Action)
		idx++
	}
	if f.DateFrom != nil {
		where = append(where, fmt.Sprintf("al.created_at >= $%d", idx))
		args = append(args, *f.DateFrom)
		idx++
	}
	if f.DateTo != nil {
		where = append(where, fmt.Sprintf("al.created_at <= $%d", idx))
		args = append(args, *f.DateTo)
		idx++
	}
	if f.Search != "" {
		where = append(where, fmt.Sprintf("(al.document_number ILIKE $%d OR al.action ILIKE $%d OR al.entity_type ILIKE $%d OR COALESCE(u.full_name,'') ILIKE $%d)", idx, idx, idx, idx))
		args = append(args, "%"+f.Search+"%")
		idx++
	}

	whereSQL := strings.Join(where, " AND ")
	var total int64
	countQ := fmt.Sprintf(`
		SELECT COUNT(*)
		FROM audit_logs al
		LEFT JOIN users u ON u.id = al.user_id
		WHERE %s
	`, whereSQL)
	if err := r.pool.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return domain.PageResult[domain.AuditLog]{}, err
	}

	q := fmt.Sprintf(`
		SELECT al.id, al.organization_id, al.user_id, COALESCE(u.full_name, ''), COALESCE(u.email, ''),
			al.branch_id, COALESCE(b.name, ''), al.action, al.entity_type, al.entity_id,
			al.document_number, al.old_values, al.new_values, al.correlation_id, al.ip_address, al.created_at
		FROM audit_logs al
		LEFT JOIN users u ON u.id = al.user_id
		LEFT JOIN branches b ON b.id = al.branch_id
		WHERE %s
		ORDER BY al.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1)
	args = append(args, f.Pagination.PageSize, f.Pagination.Offset())

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return domain.PageResult[domain.AuditLog]{}, err
	}
	defer rows.Close()

	var items []domain.AuditLog
	for rows.Next() {
		var row domain.AuditLog
		if err := rows.Scan(
			&row.ID, &row.OrganizationID, &row.UserID, &row.UserName, &row.UserEmail,
			&row.BranchID, &row.BranchName, &row.Action, &row.EntityType, &row.EntityID,
			&row.DocumentNumber, &row.OldValues, &row.NewValues, &row.CorrelationID, &row.IPAddress, &row.CreatedAt,
		); err != nil {
			return domain.PageResult[domain.AuditLog]{}, err
		}
		items = append(items, row)
	}
	return domain.NewPageResult(items, total, f.Pagination.Page, f.Pagination.PageSize), rows.Err()
}
