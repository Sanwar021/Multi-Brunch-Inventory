package pdf

import (
	"bytes"
	"fmt"
	"time"

	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/jung-kurt/gofpdf"
)

func newEnterprisePDF(title, docNumber, orgName string) *gofpdf.Fpdf {
	p := gofpdf.New("P", "mm", "A4", "")
	p.SetMargins(14, 14, 14)
	p.SetAutoPageBreak(true, 16)
	p.AddPage()

	// Navy Header Band
	p.SetFillColor(20, 38, 72)
	p.Rect(0, 0, 210, 28, "F")
	// Subtle Gold accent line
	p.SetFillColor(184, 151, 74)
	p.Rect(0, 28, 210, 1.2, "F")

	p.SetTextColor(255, 255, 255)
	p.SetFont("Helvetica", "B", 15)
	p.SetXY(14, 7)
	p.Cell(120, 7, orgName)

	p.SetFont("Helvetica", "B", 13)
	p.SetXY(120, 7)
	p.CellFormat(76, 7, title, "", 0, "R", false, 0, "")

	p.SetFont("Helvetica", "", 9)
	p.SetTextColor(215, 222, 235)
	p.SetXY(120, 15)
	p.CellFormat(76, 5, "Doc #: "+docNumber, "", 0, "R", false, 0, "")

	p.SetXY(14, 15)
	p.Cell(110, 5, "Generated "+time.Now().UTC().Format("2006-01-02 15:04 UTC"))

	p.SetTextColor(20, 24, 32)
	p.SetY(35)
	return p
}

func RenderPurchaseOrderPDF(orgName string, po *domain.PurchaseOrder) ([]byte, error) {
	p := newEnterprisePDF("PURCHASE ORDER", po.PONumber, orgName)

	p.SetFont("Helvetica", "B", 10)
	p.Cell(92, 6, "Supplier")
	p.Cell(90, 6, "Delivery Destination")
	p.Ln(6)

	p.SetFont("Helvetica", "", 9)
	p.Cell(92, 5, po.SupplierName)
	p.Cell(90, 5, fmt.Sprintf("%s / %s", po.BranchName, po.WarehouseName))
	p.Ln(5)

	exp := "-"
	if po.ExpectedDeliveryDate != nil {
		exp = *po.ExpectedDeliveryDate
	}
	p.Cell(92, 5, fmt.Sprintf("Order Date: %s   Status: %s", po.OrderDate, po.Status))
	p.Cell(90, 5, fmt.Sprintf("Expected Delivery: %s   Currency: %s", exp, po.Currency))
	p.Ln(9)

	// Table Header
	p.SetFillColor(243, 241, 236)
	p.SetFont("Helvetica", "B", 8.5)
	headers := []struct {
		w     float64
		label string
		align string
	}{
		{28, "SKU", "L"},
		{62, "Product", "L"},
		{22, "Qty", "R"},
		{24, "Unit Cost", "R"},
		{18, "Disc %", "R"},
		{28, "Line Total", "R"},
	}
	for _, h := range headers {
		p.CellFormat(h.w, 7, h.label, "1", 0, h.align, true, 0, "")
	}
	p.Ln(-1)

	p.SetFont("Helvetica", "", 8.5)
	for _, it := range po.Items {
		p.CellFormat(28, 6.5, it.ProductSKU, "1", 0, "L", false, 0, "")
		p.CellFormat(62, 6.5, truncateStr(it.ProductName, 36), "1", 0, "L", false, 0, "")
		p.CellFormat(22, 6.5, fmt.Sprintf("%s %s", it.OrderedQty.StringFixed(2), it.UnitCode), "1", 0, "R", false, 0, "")
		p.CellFormat(24, 6.5, it.UnitCost.StringFixed(2), "1", 0, "R", false, 0, "")
		p.CellFormat(18, 6.5, it.DiscountPct.StringFixed(1)+"%", "1", 0, "R", false, 0, "")
		p.CellFormat(28, 6.5, it.LineTotal.StringFixed(2), "1", 0, "R", false, 0, "")
		p.Ln(-1)
	}

	p.Ln(5)
	p.SetFont("Helvetica", "", 9.5)
	p.CellFormat(154, 6, "Subtotal:", "", 0, "R", false, 0, "")
	p.CellFormat(28, 6, po.Currency+" "+po.Subtotal.StringFixed(2), "", 0, "R", false, 0, "")
	p.Ln(5)
	p.CellFormat(154, 6, "Discount Total:", "", 0, "R", false, 0, "")
	p.CellFormat(28, 6, "-"+po.Currency+" "+po.DiscountTotal.StringFixed(2), "", 0, "R", false, 0, "")
	p.Ln(5)
	p.CellFormat(154, 6, "Tax Total:", "", 0, "R", false, 0, "")
	p.CellFormat(28, 6, po.Currency+" "+po.TaxTotal.StringFixed(2), "", 0, "R", false, 0, "")
	p.Ln(6)
	p.SetFont("Helvetica", "B", 10.5)
	p.CellFormat(154, 7, "Grand Total:", "T", 0, "R", false, 0, "")
	p.CellFormat(28, 7, po.Currency+" "+po.GrandTotal.StringFixed(2), "T", 0, "R", false, 0, "")

	if po.Notes != "" {
		p.Ln(10)
		p.SetFont("Helvetica", "B", 9)
		p.Cell(0, 5, "Notes:")
		p.Ln(5)
		p.SetFont("Helvetica", "", 8.5)
		p.MultiCell(0, 5, po.Notes, "", "L", false)
	}

	var buf bytes.Buffer
	if err := p.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func RenderGRNPDF(orgName string, grn *domain.GoodsReceivedNote) ([]byte, error) {
	p := newEnterprisePDF("GOODS RECEIVED NOTE", grn.GRNNumber, orgName)

	p.SetFont("Helvetica", "", 9)
	p.Cell(92, 5, fmt.Sprintf("PO Reference: %s", grn.PONumber))
	p.Cell(90, 5, fmt.Sprintf("Supplier: %s", grn.SupplierName))
	p.Ln(5)
	p.Cell(92, 5, fmt.Sprintf("Branch / Warehouse: %s / %s", grn.BranchName, grn.WarehouseName))
	p.Cell(90, 5, fmt.Sprintf("Received Date: %s   Status: %s", grn.ReceivedDate, grn.Status))
	p.Ln(5)
	p.Cell(92, 5, fmt.Sprintf("Delivery Ref: %s", grn.SupplierDeliveryRef))
	p.Ln(8)

	p.SetFillColor(243, 241, 236)
	p.SetFont("Helvetica", "B", 8.5)
	cols := []struct {
		w     float64
		label string
		align string
	}{
		{24, "SKU", "L"},
		{48, "Product", "L"},
		{28, "Batch", "L"},
		{24, "Expiry", "L"},
		{19, "Accepted", "R"},
		{19, "Rejected", "R"},
		{20, "Unit Cost", "R"},
	}
	for _, c := range cols {
		p.CellFormat(c.w, 7, c.label, "1", 0, c.align, true, 0, "")
	}
	p.Ln(-1)

	p.SetFont("Helvetica", "", 8.5)
	for _, it := range grn.Items {
		exp := "-"
		if it.ExpiryDate != nil {
			exp = *it.ExpiryDate
		}
		p.CellFormat(24, 6.5, it.ProductSKU, "1", 0, "L", false, 0, "")
		p.CellFormat(48, 6.5, truncateStr(it.ProductName, 26), "1", 0, "L", false, 0, "")
		p.CellFormat(28, 6.5, truncateStr(it.BatchNumber, 16), "1", 0, "L", false, 0, "")
		p.CellFormat(24, 6.5, exp, "1", 0, "L", false, 0, "")
		p.CellFormat(19, 6.5, it.AcceptedQty.StringFixed(2), "1", 0, "R", false, 0, "")
		p.CellFormat(19, 6.5, it.RejectedQty.StringFixed(2), "1", 0, "R", false, 0, "")
		p.CellFormat(20, 6.5, it.UnitCost.StringFixed(2), "1", 0, "R", false, 0, "")
		p.Ln(-1)
	}

	var buf bytes.Buffer
	if err := p.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func RenderTransferPDF(orgName string, tr *domain.StockTransfer) ([]byte, error) {
	p := newEnterprisePDF("STOCK TRANSFER ORDER", tr.TransferNumber, orgName)

	p.SetFont("Helvetica", "", 9)
	p.Cell(92, 5, fmt.Sprintf("Source: %s / %s", tr.SourceBranchName, tr.SourceWarehouseName))
	p.Cell(90, 5, fmt.Sprintf("Destination: %s / %s", tr.DestinationBranchName, tr.DestinationWarehouseName))
	p.Ln(5)
	p.Cell(92, 5, fmt.Sprintf("Status: %s", tr.Status))
	p.Cell(90, 5, fmt.Sprintf("Dispatch Ref: %s", tr.DispatchReference))
	p.Ln(8)

	p.SetFillColor(243, 241, 236)
	p.SetFont("Helvetica", "B", 8.5)
	cols := []struct {
		w     float64
		label string
		align string
	}{
		{24, "SKU", "L"},
		{52, "Product", "L"},
		{30, "Batch", "L"},
		{19, "Req", "R"},
		{19, "Disp", "R"},
		{19, "Recv", "R"},
		{19, "Dmg/Shrt", "R"},
	}
	for _, c := range cols {
		p.CellFormat(c.w, 7, c.label, "1", 0, c.align, true, 0, "")
	}
	p.Ln(-1)

	p.SetFont("Helvetica", "", 8.5)
	for _, it := range tr.Items {
		disc := it.DamagedQty.Add(it.ShortageQty)
		p.CellFormat(24, 6.5, it.ProductSKU, "1", 0, "L", false, 0, "")
		p.CellFormat(52, 6.5, truncateStr(it.ProductName, 28), "1", 0, "L", false, 0, "")
		p.CellFormat(30, 6.5, truncateStr(it.BatchNumber, 16), "1", 0, "L", false, 0, "")
		p.CellFormat(19, 6.5, it.RequestedQty.StringFixed(2), "1", 0, "R", false, 0, "")
		p.CellFormat(19, 6.5, it.DispatchedQty.StringFixed(2), "1", 0, "R", false, 0, "")
		p.CellFormat(19, 6.5, it.ReceivedQty.StringFixed(2), "1", 0, "R", false, 0, "")
		p.CellFormat(19, 6.5, disc.StringFixed(2), "1", 0, "R", false, 0, "")
		p.Ln(-1)
	}

	var buf bytes.Buffer
	if err := p.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func RenderReportTablePDF(orgName, title string, headers []string, rows [][]string) ([]byte, error) {
	p := gofpdf.New("L", "mm", "A4", "")
	p.SetMargins(12, 12, 12)
	p.SetAutoPageBreak(true, 14)
	p.AddPage()

	p.SetFillColor(20, 38, 72)
	p.Rect(0, 0, 297, 22, "F")
	p.SetFillColor(184, 151, 74)
	p.Rect(0, 22, 297, 1, "F")

	p.SetTextColor(255, 255, 255)
	p.SetFont("Helvetica", "B", 13)
	p.SetXY(12, 6)
	p.Cell(180, 6, orgName+" - "+title)
	p.SetFont("Helvetica", "", 8.5)
	p.SetXY(200, 7)
	p.CellFormat(85, 5, "Generated "+time.Now().UTC().Format("2006-01-02 15:04 UTC"), "", 0, "R", false, 0, "")

	p.SetTextColor(20, 24, 32)
	p.SetY(28)

	if len(headers) == 0 {
		headers = []string{"Report"}
	}
	colW := 273.0 / float64(len(headers))
	p.SetFillColor(243, 241, 236)
	p.SetFont("Helvetica", "B", 8)
	for _, h := range headers {
		p.CellFormat(colW, 6.5, truncateStr(h, 24), "1", 0, "L", true, 0, "")
	}
	p.Ln(-1)

	p.SetFont("Helvetica", "", 7.5)
	for _, r := range rows {
		for i := range headers {
			val := ""
			if i < len(r) {
				val = r[i]
			}
			p.CellFormat(colW, 5.8, truncateStr(val, 26), "1", 0, "L", false, 0, "")
		}
		p.Ln(-1)
	}

	var buf bytes.Buffer
	if err := p.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return s[:max-3] + "..."
}
