package tests

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/atlas-inventory/backend/internal/service"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func seedStockBalance(t *testing.T, env *TestEnv, prodID uuid.UUID, qty float64) {
	t.Helper()
	ctx := context.Background()
	po, err := env.POSvc.CreatePurchaseOrder(ctx, env.AdminAuth, service.PurchaseOrderRequest{
		SupplierID:  env.SupplierID,
		BranchID:    env.Branch1ID,
		WarehouseID: env.Wh1ID,
		Items:       []service.PurchaseOrderItemInput{{ProductID: prodID, OrderedQty: dec(qty), UnitCost: dec(10)}},
	})
	require.NoError(t, err)
	_, err = env.POSvc.SubmitPurchaseOrder(ctx, env.AdminAuth, po.ID)
	require.NoError(t, err)
	po, err = env.POSvc.ApprovePurchaseOrder(ctx, env.AdminAuth, po.ID)
	require.NoError(t, err)

	grn, err := env.GRNSvc.CreateGRN(ctx, env.AdminAuth, service.CreateGRNRequest{
		PurchaseOrderID: po.ID,
		Items:           []service.GRNItemInput{{POItemID: po.Items[0].ID, AcceptedQty: dec(qty), UnitCost: dec(10)}},
	})
	require.NoError(t, err)
	_, err = env.GRNSvc.PostGRN(ctx, env.AdminAuth, grn.ID, "seed-stock-"+grn.ID.String())
	require.NoError(t, err)
}

// Concurrency Test 1: Multiple users attempting to receive the same PO simultaneously (over-receipt prevention)
func TestConcurrentPOReceiving(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()

	// PO for 10 units
	po, err := env.POSvc.CreatePurchaseOrder(ctx, env.AdminAuth, service.PurchaseOrderRequest{
		SupplierID:  env.SupplierID,
		BranchID:    env.Branch1ID,
		WarehouseID: env.Wh1ID,
		Items:       []service.PurchaseOrderItemInput{{ProductID: env.ProdStdID, OrderedQty: dec(10), UnitCost: dec(10)}},
	})
	require.NoError(t, err)
	_, err = env.POSvc.SubmitPurchaseOrder(ctx, env.AdminAuth, po.ID)
	require.NoError(t, err)
	po, err = env.POSvc.ApprovePurchaseOrder(ctx, env.AdminAuth, po.ID)
	require.NoError(t, err)

	// Create 5 separate GRNs each attempting to receive 4 units (total 20 vs ordered 10!)
	var grnIDs []uuid.UUID
	for i := 0; i < 5; i++ {
		g, err := env.GRNSvc.CreateGRN(ctx, env.AdminAuth, service.CreateGRNRequest{
			PurchaseOrderID: po.ID,
			Items:           []service.GRNItemInput{{POItemID: po.Items[0].ID, AcceptedQty: dec(4), UnitCost: dec(10)}},
		})
		require.NoError(t, err)
		grnIDs = append(grnIDs, g.ID)
	}

	// Race all 5 GRN Post requests simultaneously!
	var wg sync.WaitGroup
	start := make(chan struct{})
	var succeeded atomic.Int32
	for i, gid := range grnIDs {
		wg.Add(1)
		go func(idx int, id uuid.UUID) {
			defer wg.Done()
			<-start
			if _, err := env.GRNSvc.PostGRN(ctx, env.AdminAuth, id, fmt.Sprintf("race-po-grn-%d", idx)); err == nil {
				succeeded.Add(1)
			}
		}(i, gid)
	}
	close(start)
	wg.Wait()

	// Only 2 GRNs (2 * 4 = 8 <= 10) may succeed; 3rd/4th/5th would exceed 10 and must roll back!
	require.Equal(t, int32(2), succeeded.Load(), "exactly 2 GRNs of 4 units should post against a PO of 10")

	poAfter, err := env.POSvc.GetPurchaseOrder(ctx, env.AdminAuth, po.ID)
	require.NoError(t, err)
	require.True(t, poAfter.Items[0].ReceivedBaseQty.Equal(dec(8)))
	require.Equal(t, "PARTIALLY_RECEIVED", poAfter.Status)

	rec, err := env.Engine.Reconcile(ctx, env.AdminAuth, nil)
	require.NoError(t, err)
	require.True(t, rec.Consistent)
}

// Concurrency Test 2: Multiple users attempting to post the same GRN more than once (with & without idempotency key)
func TestConcurrentDuplicateGRNPosting(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()

	po, err := env.POSvc.CreatePurchaseOrder(ctx, env.AdminAuth, service.PurchaseOrderRequest{
		SupplierID:  env.SupplierID,
		BranchID:    env.Branch1ID,
		WarehouseID: env.Wh1ID,
		Items:       []service.PurchaseOrderItemInput{{ProductID: env.ProdStdID, OrderedQty: dec(15), UnitCost: dec(10)}},
	})
	require.NoError(t, err)
	_, _ = env.POSvc.SubmitPurchaseOrder(ctx, env.AdminAuth, po.ID)
	po, _ = env.POSvc.ApprovePurchaseOrder(ctx, env.AdminAuth, po.ID)

	grnA, err := env.GRNSvc.CreateGRN(ctx, env.AdminAuth, service.CreateGRNRequest{
		PurchaseOrderID: po.ID,
		Items:           []service.GRNItemInput{{POItemID: po.Items[0].ID, AcceptedQty: dec(5), UnitCost: dec(10)}},
	})
	require.NoError(t, err)

	// Case A: 8 goroutines racing PostGRN WITH THE SAME Idempotency-Key -> all return success (replayed), stock += 5 ONCE
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := env.GRNSvc.PostGRN(ctx, env.AdminAuth, grnA.ID, "shared-idem-key-A")
			require.NoError(t, err)
		}()
	}
	close(start)
	wg.Wait()

	// Case B: 8 goroutines racing PostGRN on grnB WITHOUT idempotency key -> exactly 1 succeeds, 7 rejected with state conflict
	grnB, err := env.GRNSvc.CreateGRN(ctx, env.AdminAuth, service.CreateGRNRequest{
		PurchaseOrderID: po.ID,
		Items:           []service.GRNItemInput{{POItemID: po.Items[0].ID, AcceptedQty: dec(5), UnitCost: dec(10)}},
	})
	require.NoError(t, err)

	var wgB sync.WaitGroup
	startB := make(chan struct{})
	var okB atomic.Int32
	for i := 0; i < 8; i++ {
		wgB.Add(1)
		go func() {
			defer wgB.Done()
			<-startB
			if _, err := env.GRNSvc.PostGRN(ctx, env.AdminAuth, grnB.ID, ""); err == nil {
				okB.Add(1)
			}
		}()
	}
	close(startB)
	wgB.Wait()
	require.Equal(t, int32(1), okB.Load(), "only one concurrent post without idempotency key may succeed")

	bals, err := env.Engine.ListBalances(ctx, env.AdminAuth, service.BalanceFilter{
		OrganizationID: env.OrgID, BranchID: &env.Branch1ID, ProductID: &env.ProdStdID, Pagination: domain.PaginationParams{Page: 1, PageSize: 10},
	})
	require.NoError(t, err)
	require.True(t, bals.Items[0].OnHandQty.Equal(dec(10)), "5 from grnA + 5 from grnB = 10 exactly")

	rec, err := env.Engine.Reconcile(ctx, env.AdminAuth, nil)
	require.NoError(t, err)
	require.True(t, rec.Consistent)
}

// Concurrency Test 3: Concurrent stock dispatch / issue against limited available stock
func TestConcurrentStockIssueAndDispatch(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()
	seedStockBalance(t, env, env.ProdStdID, 10)

	var wg sync.WaitGroup
	start := make(chan struct{})
	var okCount atomic.Int32
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			_, err := env.Engine.IssueStock(ctx, env.AdminAuth, service.IssueStockRequest{
				BranchID: env.Branch1ID, WarehouseID: env.Wh1ID, ProductID: env.ProdStdID,
				Quantity: dec(4), ReferenceNumber: fmt.Sprintf("SO-CONC-%d", idx), Reason: "Concurrent dispatch test",
			}, "")
			if err == nil {
				okCount.Add(1)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	require.Equal(t, int32(2), okCount.Load(), "10 available units allow at most 2 dispatches of 4 units")

	bals, err := env.Engine.ListBalances(ctx, env.AdminAuth, service.BalanceFilter{
		OrganizationID: env.OrgID, BranchID: &env.Branch1ID, ProductID: &env.ProdStdID, Pagination: domain.PaginationParams{Page: 1, PageSize: 10},
	})
	require.NoError(t, err)
	require.True(t, bals.Items[0].OnHandQty.Equal(dec(2)))
	require.True(t, bals.Items[0].AvailableQty.Equal(dec(2)))

	rec, err := env.Engine.Reconcile(ctx, env.AdminAuth, nil)
	require.NoError(t, err)
	require.True(t, rec.Consistent)
}

// Concurrency Test 4: Concurrent reservations against limited available stock
func TestConcurrentStockReservations(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()
	seedStockBalance(t, env, env.ProdStdID, 10)

	var wg sync.WaitGroup
	start := make(chan struct{})
	var okCount atomic.Int32
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			_, err := env.Engine.CreateReservation(ctx, env.AdminAuth, service.CreateReservationRequest{
				BranchID: env.Branch1ID, WarehouseID: env.Wh1ID, ProductID: env.ProdStdID,
				Quantity: dec(3), ReferenceNumber: fmt.Sprintf("RES-CONC-%d", idx),
			}, "")
			if err == nil {
				okCount.Add(1)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	require.Equal(t, int32(3), okCount.Load(), "10 units allow at most 3 reservations of 3 units")

	bals, err := env.Engine.ListBalances(ctx, env.AdminAuth, service.BalanceFilter{
		OrganizationID: env.OrgID, BranchID: &env.Branch1ID, ProductID: &env.ProdStdID, Pagination: domain.PaginationParams{Page: 1, PageSize: 10},
	})
	require.NoError(t, err)
	require.True(t, bals.Items[0].ReservedQty.Equal(dec(9)))
	require.True(t, bals.Items[0].AvailableQty.Equal(dec(1)))

	rec, err := env.Engine.Reconcile(ctx, env.AdminAuth, nil)
	require.NoError(t, err)
	require.True(t, rec.Consistent)
}

// Concurrency Test 5: Concurrent duplicate transfer dispatch & concurrent duplicate transfer receiving
func TestConcurrentDuplicateTransferDispatchAndReceive(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()
	seedStockBalance(t, env, env.ProdStdID, 12)

	tr, err := env.TransferSvc.CreateTransfer(ctx, env.AdminAuth, service.CreateTransferRequest{
		SourceBranchID: env.Branch1ID, SourceWarehouseID: env.Wh1ID,
		DestinationBranchID: env.Branch2ID, DestinationWarehouseID: env.Wh2ID,
		Items: []service.TransferItemInput{{ProductID: env.ProdStdID, RequestedQty: dec(7)}},
	})
	require.NoError(t, err)
	_, _ = env.TransferSvc.TransitionTransfer(ctx, env.AdminAuth, tr.ID, "SUBMIT", "")
	tr, _ = env.TransferSvc.TransitionTransfer(ctx, env.AdminAuth, tr.ID, "APPROVE", "")

	// Race Dispatch 8 times
	var wgDisp sync.WaitGroup
	startD := make(chan struct{})
	var dispOK atomic.Int32
	for i := 0; i < 8; i++ {
		wgDisp.Add(1)
		go func() {
			defer wgDisp.Done()
			<-startD
			if _, err := env.TransferSvc.DispatchTransfer(ctx, env.AdminAuth, tr.ID, service.DispatchTransferRequest{DispatchReference: "TRK"}, ""); err == nil {
				dispOK.Add(1)
			}
		}()
	}
	close(startD)
	wgDisp.Wait()
	require.Equal(t, int32(1), dispOK.Load(), "transfer must only be dispatched once")

	// Race Receive 8 times
	var wgRecv sync.WaitGroup
	startR := make(chan struct{})
	var recvOK atomic.Int32
	for i := 0; i < 8; i++ {
		wgRecv.Add(1)
		go func() {
			defer wgRecv.Done()
			<-startR
			if _, err := env.TransferSvc.ReceiveTransfer(ctx, env.AdminAuth, tr.ID, service.ReceiveTransferRequest{
				Items: []service.ReceiveTransferItemInput{{TransferItemID: tr.Items[0].ID, AcceptedQty: dec(7)}},
			}, ""); err == nil {
				recvOK.Add(1)
			}
		}()
	}
	close(startR)
	wgRecv.Wait()
	require.Equal(t, int32(1), recvOK.Load(), "transfer must only be received once")

	// Verify conservation: 5 left at Branch1, 7 at Branch2, 0 in-transit!
	b1, _ := env.Engine.ListBalances(ctx, env.AdminAuth, service.BalanceFilter{OrganizationID: env.OrgID, BranchID: &env.Branch1ID, ProductID: &env.ProdStdID, Pagination: domain.PaginationParams{Page: 1, PageSize: 10}})
	b2, _ := env.Engine.ListBalances(ctx, env.AdminAuth, service.BalanceFilter{OrganizationID: env.OrgID, BranchID: &env.Branch2ID, ProductID: &env.ProdStdID, Pagination: domain.PaginationParams{Page: 1, PageSize: 10}})
	require.True(t, b1.Items[0].OnHandQty.Equal(dec(5)))
	require.True(t, b2.Items[0].OnHandQty.Equal(dec(7)))
	require.True(t, b2.Items[0].InTransitQty.IsZero())

	rec, err := env.Engine.Reconcile(ctx, env.AdminAuth, nil)
	require.NoError(t, err)
	require.True(t, rec.Consistent)
}

// Concurrency Test 6: Concurrent inventory adjustments against the same balance
func TestConcurrentStockAdjustments(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()
	seedStockBalance(t, env, env.ProdStdID, 9)

	var adjIDs []uuid.UUID
	for i := 0; i < 8; i++ {
		a, err := env.AdjCntSvc.CreateAdjustment(ctx, env.AdminAuth, service.CreateAdjustmentRequest{
			BranchID: env.Branch1ID, WarehouseID: env.Wh1ID, ProductID: env.ProdStdID,
			AdjustmentType: "DECREASE", Quantity: dec(2), Reason: "Concurrent adjustment check", SubmitImmediately: true,
		})
		require.NoError(t, err)
		_, err = env.AdjCntSvc.ApproveOrRejectAdjustment(ctx, env.AdminAuth, a.ID, true, "")
		require.NoError(t, err)
		adjIDs = append(adjIDs, a.ID)
	}

	var wg sync.WaitGroup
	start := make(chan struct{})
	var posted atomic.Int32
	for i, aid := range adjIDs {
		wg.Add(1)
		go func(idx int, id uuid.UUID) {
			defer wg.Done()
			<-start
			if _, err := env.AdjCntSvc.PostAdjustment(ctx, env.AdminAuth, id, fmt.Sprintf("adj-race-%d", idx)); err == nil {
				posted.Add(1)
			}
		}(i, aid)
	}
	close(start)
	wg.Wait()

	require.Equal(t, int32(4), posted.Load(), "9 units allow at most 4 decrease adjustments of 2 units")

	bals, err := env.Engine.ListBalances(ctx, env.AdminAuth, service.BalanceFilter{
		OrganizationID: env.OrgID, BranchID: &env.Branch1ID, ProductID: &env.ProdStdID, Pagination: domain.PaginationParams{Page: 1, PageSize: 10},
	})
	require.NoError(t, err)
	require.True(t, bals.Items[0].OnHandQty.Equal(decimal.NewFromInt(1)))

	rec, err := env.Engine.Reconcile(ctx, env.AdminAuth, nil)
	require.NoError(t, err)
	require.True(t, rec.Consistent)
}
