package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/atlas-inventory/backend/internal/server"
	"github.com/atlas-inventory/backend/internal/service"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

// Workflow 1 & 2 & 3 & 4 & 5: Procurement, Partial/Full GRN, Expiry & Quarantine, Multi-Branch Transfer, Reorders, Counts, Ledger Immutability
func TestEndToEndBusinessWorkflows(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()

	// --- WORKFLOW 1: PROCUREMENT (PO -> Approve -> Partial GRN -> Complete GRN -> Close) ---
	po, err := env.POSvc.CreatePurchaseOrder(ctx, env.AdminAuth, service.PurchaseOrderRequest{
		SupplierID:  env.SupplierID,
		BranchID:    env.Branch1ID,
		WarehouseID: env.Wh1ID,
		Items: []service.PurchaseOrderItemInput{
			{ProductID: env.ProdStdID, OrderedQty: dec(20), UnitCost: dec(10)},
			{ProductID: env.ProdExpID, OrderedQty: dec(10), UnitCost: dec(25)},
		},
	})
	require.NoError(t, err)
	require.Equal(t, "DRAFT", po.Status)

	po, err = env.POSvc.SubmitPurchaseOrder(ctx, env.AdminAuth, po.ID)
	require.NoError(t, err)
	require.Equal(t, "SUBMITTED", po.Status)

	po, err = env.POSvc.ApprovePurchaseOrder(ctx, env.AdminAuth, po.ID)
	require.NoError(t, err)
	require.Equal(t, "APPROVED", po.Status)

	// Verify approving PO increased incoming_qty, NOT on_hand_qty!
	bals, err := env.Engine.ListBalances(ctx, env.AdminAuth, service.BalanceFilter{
		OrganizationID: env.OrgID, BranchID: &env.Branch1ID, Pagination: domain.PaginationParams{Page: 1, PageSize: 50},
	})
	require.NoError(t, err)
	for _, b := range bals.Items {
		require.True(t, b.OnHandQty.IsZero(), "approved PO must never increase physical on-hand stock")
		if b.ProductID == env.ProdStdID {
			require.True(t, b.IncomingQty.Equal(dec(20)))
		}
	}

	poItems := map[string]domain.PurchaseOrderItem{}
	for _, it := range po.Items {
		poItems[it.ProductID.String()] = it
	}

	// Partial GRN: 12 accepted + 2 rejected on ProdStd; 10 accepted on ProdExp with future expiry
	mfg := time.Now().UTC().AddDate(0, -1, 0).Format("2006-01-02")
	expFuture := time.Now().UTC().AddDate(0, 6, 0).Format("2006-01-02")
	grn1, err := env.GRNSvc.CreateGRN(ctx, env.AdminAuth, service.CreateGRNRequest{
		PurchaseOrderID: po.ID,
		Items: []service.GRNItemInput{
			{POItemID: poItems[env.ProdStdID.String()].ID, AcceptedQty: dec(12), RejectedQty: dec(2), UnitCost: dec(10), RejectionReason: "Crushed carton"},
			{POItemID: poItems[env.ProdExpID.String()].ID, AcceptedQty: dec(10), RejectedQty: dec(0), BatchNumber: "LOT-REAG-01", ManufacturingDate: &mfg, ExpiryDate: &expFuture, UnitCost: dec(25)},
		},
	})
	require.NoError(t, err)

	grn1, err = env.GRNSvc.PostGRN(ctx, env.AdminAuth, grn1.ID, "idem-grn1")
	require.NoError(t, err)
	require.Equal(t, "POSTED", grn1.Status)

	// PO should now be PARTIALLY_RECEIVED (ProdStd still owes 8 good units)
	po, err = env.POSvc.GetPurchaseOrder(ctx, env.AdminAuth, po.ID)
	require.NoError(t, err)
	require.Equal(t, "PARTIALLY_RECEIVED", po.Status)

	// Complete remaining 8 units via 2nd GRN
	grn2, err := env.GRNSvc.CreateGRN(ctx, env.AdminAuth, service.CreateGRNRequest{
		PurchaseOrderID: po.ID,
		Items: []service.GRNItemInput{
			{POItemID: poItems[env.ProdStdID.String()].ID, AcceptedQty: dec(8), RejectedQty: dec(0), UnitCost: dec(10)},
		},
	})
	require.NoError(t, err)
	_, err = env.GRNSvc.PostGRN(ctx, env.AdminAuth, grn2.ID, "idem-grn2")
	require.NoError(t, err)

	po, err = env.POSvc.GetPurchaseOrder(ctx, env.AdminAuth, po.ID)
	require.NoError(t, err)
	require.Equal(t, "FULLY_RECEIVED", po.Status)

	po, err = env.POSvc.CancelOrClosePurchaseOrder(ctx, env.AdminAuth, po.ID, true, "")
	require.NoError(t, err)
	require.Equal(t, "CLOSED", po.Status)

	// Verify ProdStd has 20 on-hand (NOT 22 from rejected) and 2 damaged, 0 incoming!
	stdBals, err := env.Engine.ListBalances(ctx, env.AdminAuth, service.BalanceFilter{
		OrganizationID: env.OrgID, BranchID: &env.Branch1ID, ProductID: &env.ProdStdID, Pagination: domain.PaginationParams{Page: 1, PageSize: 20},
	})
	require.NoError(t, err)
	require.Len(t, stdBals.Items, 1)
	require.True(t, stdBals.Items[0].OnHandQty.Equal(dec(20)))
	require.True(t, stdBals.Items[0].DamagedQty.Equal(dec(2)))
	require.True(t, stdBals.Items[0].IncomingQty.IsZero())

	// --- WORKFLOW 3: EXPIRY & QUARANTINE ENFORCEMENT ---
	// 3a. Verify expired GRN receipt is blocked
	expPast := time.Now().UTC().AddDate(0, 0, -5).Format("2006-01-02")
	poExp, err := env.POSvc.CreatePurchaseOrder(ctx, env.AdminAuth, service.PurchaseOrderRequest{
		SupplierID: env.SupplierID, BranchID: env.Branch1ID, WarehouseID: env.Wh1ID,
		Items: []service.PurchaseOrderItemInput{{ProductID: env.ProdExpID, OrderedQty: dec(5), UnitCost: dec(25)}},
	})
	require.NoError(t, err)
	_, _ = env.POSvc.SubmitPurchaseOrder(ctx, env.AdminAuth, poExp.ID)
	poExp, _ = env.POSvc.ApprovePurchaseOrder(ctx, env.AdminAuth, poExp.ID)
	_, err = env.GRNSvc.CreateGRN(ctx, env.AdminAuth, service.CreateGRNRequest{
		PurchaseOrderID: poExp.ID,
		Items: []service.GRNItemInput{{
			POItemID: poExp.Items[0].ID, AcceptedQty: dec(5), BatchNumber: "LOT-EXPIRED", ExpiryDate: &expPast, UnitCost: dec(25),
		}},
	})
	require.Error(t, err, "accepting an already-expired batch must fail validation")
	_, _ = env.POSvc.CancelOrClosePurchaseOrder(ctx, env.AdminAuth, poExp.ID, false, "Cleanup test PO")

	// 3b. Quarantine batch -> available drops to 0, allocation blocked -> Release -> restored
	batches, err := env.BatchSvc.ListBatches(ctx, env.AdminAuth, service.BatchFilter{
		OrganizationID: env.OrgID, ProductID: &env.ProdExpID, Pagination: domain.PaginationParams{Page: 1, PageSize: 10},
	})
	require.NoError(t, err)
	require.Len(t, batches.Items, 1)
	lotID := batches.Items[0].ID

	qBatch, err := env.BatchSvc.QuarantineOrRecall(ctx, env.AdminAuth, lotID, false, "Cold chain excursion")
	require.NoError(t, err)
	require.Equal(t, "QUARANTINED", qBatch.Status)
	require.True(t, qBatch.AvailableQty.IsZero())
	require.True(t, qBatch.QuarantinedQty.Equal(dec(10)))

	// Attempt to reserve quarantined batch must fail
	_, err = env.Engine.CreateReservation(ctx, env.AdminAuth, service.CreateReservationRequest{
		BranchID: env.Branch1ID, WarehouseID: env.Wh1ID, ProductID: env.ProdExpID, BatchID: &lotID, Quantity: dec(2),
	}, "")
	require.Error(t, err)

	// Release quarantine -> available returns to 10
	relBatch, err := env.BatchSvc.ReleaseQuarantine(ctx, env.AdminAuth, lotID, "QA cleared")
	require.NoError(t, err)
	require.Equal(t, "ACTIVE", relBatch.Status)
	require.True(t, relBatch.AvailableQty.Equal(dec(10)))

	// --- WORKFLOW 2: MULTI-BRANCH STOCK TRANSFER (Approve -> Dispatch -> Partial Receive -> Receive -> Close) ---
	tr, err := env.TransferSvc.CreateTransfer(ctx, env.AdminAuth, service.CreateTransferRequest{
		SourceBranchID: env.Branch1ID, SourceWarehouseID: env.Wh1ID,
		DestinationBranchID: env.Branch2ID, DestinationWarehouseID: env.Wh2ID,
		Items: []service.TransferItemInput{
			{ProductID: env.ProdExpID, SourceBatchID: &lotID, RequestedQty: dec(6)},
		},
	})
	require.NoError(t, err)
	_, err = env.TransferSvc.TransitionTransfer(ctx, env.AdminAuth, tr.ID, "SUBMIT", "")
	require.NoError(t, err)
	_, err = env.TransferSvc.TransitionTransfer(ctx, env.AdminAuth, tr.ID, "APPROVE", "")
	require.NoError(t, err)
	tr, err = env.TransferSvc.DispatchTransfer(ctx, env.AdminAuth, tr.ID, service.DispatchTransferRequest{DispatchReference: "TRK-1"}, "idem-disp-1")
	require.NoError(t, err)
	require.Equal(t, "DISPATCHED", tr.Status)

	// Verify source reduced to 4 and dest in-transit is 6
	srcLot, err := env.BatchSvc.GetBatch(ctx, env.AdminAuth, lotID)
	require.NoError(t, err)
	require.True(t, srcLot.OnHandQty.Equal(dec(4)))

	// Partial receive 4 accepted
	tr, err = env.TransferSvc.ReceiveTransfer(ctx, env.AdminAuth, tr.ID, service.ReceiveTransferRequest{
		Items: []service.ReceiveTransferItemInput{{TransferItemID: tr.Items[0].ID, AcceptedQty: dec(4)}},
	}, "idem-recv-1")
	require.NoError(t, err)
	require.Equal(t, "PARTIALLY_RECEIVED", tr.Status)

	// Receive remaining 2 (1 accepted, 1 damaged in transit)
	tr, err = env.TransferSvc.ReceiveTransfer(ctx, env.AdminAuth, tr.ID, service.ReceiveTransferRequest{
		Items: []service.ReceiveTransferItemInput{{TransferItemID: tr.Items[0].ID, AcceptedQty: dec(1), DamagedQty: dec(1)}},
	}, "idem-recv-2")
	require.NoError(t, err)
	require.Equal(t, "RECEIVED", tr.Status)

	// Verify destination batch preserved batch number & expiry date!
	destBatches, err := env.BatchSvc.ListBatches(ctx, env.AdminAuth, service.BatchFilter{
		OrganizationID: env.OrgID, BranchID: &env.Branch2ID, ProductID: &env.ProdExpID, Pagination: domain.PaginationParams{Page: 1, PageSize: 10},
	})
	require.NoError(t, err)
	require.Len(t, destBatches.Items, 1)
	require.Equal(t, "LOT-REAG-01", destBatches.Items[0].BatchNumber)
	require.Equal(t, expFuture, *destBatches.Items[0].ExpiryDate)
	require.True(t, destBatches.Items[0].OnHandQty.Equal(dec(5)))

	// --- WORKFLOW 4: REORDER MANAGEMENT (Issue stock below ROP -> Generate -> Convert to Draft PO) ---
	_, err = env.Engine.IssueStock(ctx, env.AdminAuth, service.IssueStockRequest{
		BranchID: env.Branch1ID, WarehouseID: env.Wh1ID, ProductID: env.ProdStdID,
		Quantity: dec(12), ReferenceNumber: "SO-100", Reason: "Sales fulfillment",
	}, "idem-issue-1")
	require.NoError(t, err) // On-hand drops from 20 -> 8 (ROP is 15!)

	sugs, err := env.ReorderSvc.GenerateSuggestions(ctx, env.AdminAuth, &env.Branch1ID)
	require.NoError(t, err)
	var stdSugID string
	for _, s := range sugs {
		if s.ProductID == env.ProdStdID {
			stdSugID = s.ID.String()
			require.Contains(t, []string{"URGENT", "REORDER"}, s.Urgency)
			require.True(t, s.SuggestedQty.IsPositive())
			require.NotEmpty(t, s.Explanation)
		}
	}
	require.NotEmpty(t, stdSugID)

	draftPOs, err := env.ReorderSvc.ConvertToDraftPOs(ctx, env.AdminAuth, service.ConvertSuggestionsRequest{
		SuggestionIDs: []uuid.UUID{uuid.MustParse(stdSugID)},
	})
	require.NoError(t, err)
	require.Len(t, draftPOs, 1)
	require.Equal(t, "DRAFT", draftPOs[0].Status, "converted PO must remain DRAFT until authorized approval")

	// --- EXPIRED BATCH ALLOCATION BLOCKING & PHYSICAL COUNT CONCURRENT DELTA ---
	// Mark existing Branch1 batch expiry_date to yesterday -> IssueStock & Reservation must block it!
	_, err = env.Pool.Exec(ctx, `UPDATE inventory_batches SET expiry_date = CURRENT_DATE - 1 WHERE id = $1`, lotID)
	require.NoError(t, err)
	_, err = env.Engine.IssueStock(ctx, env.AdminAuth, service.IssueStockRequest{
		BranchID: env.Branch1ID, WarehouseID: env.Wh1ID, ProductID: env.ProdExpID, BatchID: &lotID,
		Quantity: dec(1), Reason: "Attempt expired issue",
	}, "")
	require.Error(t, err, "expired batch must be blocked from stock issue")
	_, err = env.Engine.CreateReservation(ctx, env.AdminAuth, service.CreateReservationRequest{
		BranchID: env.Branch1ID, WarehouseID: env.Wh1ID, ProductID: env.ProdExpID, BatchID: &lotID,
		Quantity: dec(1),
	}, "")
	require.Error(t, err, "expired batch must be blocked from reservation")

	// Physical stock count with concurrent movement during count
	cnt, err := env.AdjCntSvc.CreateCountSession(ctx, env.AdminAuth, service.CreateCountSessionRequest{
		BranchID: env.Branch1ID, WarehouseID: env.Wh1ID, CountType: "CYCLE", ProductIDs: []uuid.UUID{env.ProdStdID},
	})
	require.NoError(t, err)
	require.Len(t, cnt.Items, 1) // SystemQtyAtStart = 8
	// Concurrent issue of 2 units while counting
	_, err = env.Engine.IssueStock(ctx, env.AdminAuth, service.IssueStockRequest{
		BranchID: env.Branch1ID, WarehouseID: env.Wh1ID, ProductID: env.ProdStdID, Quantity: dec(2), Reason: "Sold during count",
	}, "")
	require.NoError(t, err) // Live system is now 6!
	// Counter counted 5 physically
	_, err = env.AdjCntSvc.RecordCounts(ctx, env.AdminAuth, cnt.ID, service.RecordCountItemsRequest{
		Items: []struct {
			CountItemID uuid.UUID       `json:"count_item_id" validate:"required"`
			CountedQty  decimal.Decimal `json:"counted_qty"`
			Notes       string          `json:"notes"`
		}{{CountItemID: cnt.Items[0].ID, CountedQty: dec(5), Notes: "1 unit missing"}},
	})
	require.NoError(t, err)
	_, err = env.AdjCntSvc.SubmitCountSession(ctx, env.AdminAuth, cnt.ID)
	require.NoError(t, err)
	postedCnt, err := env.AdjCntSvc.PostCountSession(ctx, env.AdminAuth, cnt.ID)
	require.NoError(t, err)
	require.Equal(t, "POSTED", postedCnt.Status)
	require.True(t, postedCnt.Items[0].VarianceQty.Equal(dec(-1)), "variance must compare against live system qty at post (5 - 6 = -1)")

	// --- LEDGER IMMUTABILITY & RECONCILIATION CHECK ---
	_, err = env.Pool.Exec(ctx, `DELETE FROM stock_ledger`)
	require.Error(t, err, "stock_ledger DELETE must be rejected by DB trigger")
	_, err = env.Pool.Exec(ctx, `UPDATE stock_ledger SET quantity_change = 999`)
	require.Error(t, err, "stock_ledger UPDATE must be rejected by DB trigger")

	rec, err := env.Engine.Reconcile(ctx, env.AdminAuth, nil)
	require.NoError(t, err)
	require.True(t, rec.Consistent, "balances and stock ledger must reconcile with zero discrepancies")
	require.Equal(t, 0, rec.DiscrepancyCount)
}

// Workflow 6: HTTP RBAC & Branch-Level Data Isolation Verification
func TestRBACAndBranchIsolationHTTP(t *testing.T) {
	env := setupTestEnv(t)
	router := server.BuildRouter(env.Pool, env.Cfg, discardLogger())

	login := func(email string) string {
		body, _ := json.Marshal(map[string]string{"email": email, "password": "TestPass@123"})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)
		var resp struct {
			Data struct {
				AccessToken string `json:"access_token"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		return resp.Data.AccessToken
	}

	br1Token := login("mgr1@test.io")
	staff1Token := login("staff1@test.io")
	auditorToken := login("auditor@test.io")

	doReq := func(method, path, token string, payload any) *httptest.ResponseRecorder {
		var b []byte
		if payload != nil {
			b, _ = json.Marshal(payload)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	// Branch1 Manager CAN access Branch1 overview, CANNOT access Branch2 overview (403!)
	w1 := doReq(http.MethodGet, "/api/v1/branches/"+env.Branch1ID.String(), br1Token, nil)
	require.Equal(t, http.StatusOK, w1.Code)
	w2 := doReq(http.MethodGet, "/api/v1/branches/"+env.Branch2ID.String(), br1Token, nil)
	require.Equal(t, http.StatusForbidden, w2.Code, "branch manager must be blocked from unauthorized branch API requests")

	// Branch1 Manager querying balances with ?branch_id=Branch2 gets 403!
	w3 := doReq(http.MethodGet, "/api/v1/inventory/balances?branch_id="+env.Branch2ID.String(), br1Token, nil)
	require.Equal(t, http.StatusForbidden, w3.Code)

	// Auditor (read-only) CAN read reconciliation & reports, CANNOT create PO or adjust inventory (403!)
	w4 := doReq(http.MethodGet, "/api/v1/inventory/reconciliation", auditorToken, nil)
	require.Equal(t, http.StatusOK, w4.Code)
	w5 := doReq(http.MethodPost, "/api/v1/purchase-orders", auditorToken, map[string]any{
		"supplier_id": env.SupplierID, "branch_id": env.Branch1ID, "warehouse_id": env.Wh1ID,
		"items": []map[string]any{{"product_id": env.ProdStdID, "ordered_qty": "5"}},
	})
	require.Equal(t, http.StatusForbidden, w5.Code)

	// Inventory Staff CAN create a draft PO, CANNOT approve a PO (403!)
	w6 := doReq(http.MethodPost, "/api/v1/purchase-orders", staff1Token, map[string]any{
		"supplier_id": env.SupplierID, "branch_id": env.Branch1ID, "warehouse_id": env.Wh1ID,
		"items": []map[string]any{{"product_id": env.ProdStdID, "ordered_qty": "5"}},
	})
	require.Equal(t, http.StatusCreated, w6.Code)
	var poResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w6.Body.Bytes(), &poResp))

	w7 := doReq(http.MethodPost, "/api/v1/purchase-orders/"+poResp.Data.ID+"/approve", staff1Token, nil)
	require.Equal(t, http.StatusForbidden, w7.Code)
}
