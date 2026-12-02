package service

import (
	"testing"

	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestSortBalanceKeysDeterministic(t *testing.T) {
	org := uuid.New()
	b1 := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	b2 := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	w1 := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	p1 := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")

	keys := []BalanceKey{
		{OrganizationID: org, BranchID: b2, WarehouseID: w1, ProductID: p1},
		{OrganizationID: org, BranchID: b1, WarehouseID: w1, ProductID: p1},
		{OrganizationID: org, BranchID: b1, WarehouseID: w1, ProductID: p1}, // duplicate
	}
	sorted := SortBalanceKeys(keys)
	require.Len(t, sorted, 2)
	require.Equal(t, b1, sorted[0].BranchID)
	require.Equal(t, b2, sorted[1].BranchID)
}

func TestValidateBatchExpiryDates(t *testing.T) {
	mfg := "2026-01-10"
	expValid := "2030-06-01"
	expBeforeMfg := "2025-12-01"
	expPast := "2020-01-01"

	// Missing batch when track_batch=true
	err := validateBatchExpiryDates("SKU-1", true, false, "", nil, nil, true)
	require.Error(t, err)

	// Missing expiry when track_expiry=true
	err = validateBatchExpiryDates("SKU-1", true, true, "LOT-1", &mfg, nil, true)
	require.Error(t, err)

	// Expiry before mfg date
	err = validateBatchExpiryDates("SKU-1", true, true, "LOT-1", &mfg, &expBeforeMfg, true)
	require.Error(t, err)

	// Expired batch rejected when accepting sellable stock
	err = validateBatchExpiryDates("SKU-1", true, true, "LOT-1", &mfg, &expPast, true)
	require.Error(t, err)

	// Valid future expiry passes
	err = validateBatchExpiryDates("SKU-1", true, true, "LOT-1", &mfg, &expValid, true)
	require.NoError(t, err)
}

func TestValidateProductRequest(t *testing.T) {
	req := ProductRequest{
		PurchasePrice: decimal.NewFromInt(-5),
	}
	require.Error(t, validateProductRequest(&req))

	req = ProductRequest{
		PurchasePrice: decimal.NewFromInt(10),
		SellingPrice:  decimal.NewFromInt(20),
		ReorderPoint:  decimal.NewFromInt(100),
		MaxStockLevel: decimal.NewFromInt(50),
	}
	require.Error(t, validateProductRequest(&req))

	// TrackExpiry automatically enables TrackBatch
	req = ProductRequest{
		PurchasePrice: decimal.NewFromInt(10),
		SellingPrice:  decimal.NewFromInt(20),
		ReorderPoint:  decimal.NewFromInt(20),
		MaxStockLevel: decimal.NewFromInt(100),
		TrackExpiry:   true,
	}
	require.NoError(t, validateProductRequest(&req))
	require.True(t, req.TrackBatch)
}

func TestAuthContextPermissionsAndBranchIsolation(t *testing.T) {
	br1 := uuid.New()
	br2 := uuid.New()
	auth := &domain.AuthContext{
		UserID:            uuid.New(),
		OrganizationID:    uuid.New(),
		AllBranchesAccess: false,
		AllowedBranchIDs:  []uuid.UUID{br1},
		AllowedBranchMap:  map[uuid.UUID]bool{br1: true},
		Permissions:       map[string]bool{domain.PermPORead: true, domain.PermGRNWrite: true},
	}
	require.True(t, auth.HasPermission(domain.PermPORead))
	require.False(t, auth.HasPermission(domain.PermPOApprove))
	require.True(t, auth.CanAccessBranch(br1))
	require.False(t, auth.CanAccessBranch(br2))

	admin := &domain.AuthContext{AllBranchesAccess: true}
	require.True(t, admin.CanAccessBranch(br2))
}
