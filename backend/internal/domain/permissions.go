package domain

type PermissionDef struct {
	Code        string
	Resource    string
	Action      string
	Description string
}

const (
	PermDashboardRead        = "dashboard:read"
	PermOrgRead              = "org:read"
	PermOrgManage            = "org:manage"
	PermBranchesRead         = "branches:read"
	PermBranchesWrite        = "branches:write"
	PermWarehousesRead       = "warehouses:read"
	PermWarehousesWrite      = "warehouses:write"
	PermProductsRead         = "products:read"
	PermProductsWrite        = "products:write"
	PermProductsImport       = "products:import"
	PermProductsExport       = "products:export"
	PermSuppliersRead        = "suppliers:read"
	PermSuppliersWrite       = "suppliers:write"
	PermPORead               = "po:read"
	PermPOWrite              = "po:write"
	PermPOSubmit             = "po:submit"
	PermPOApprove            = "po:approve"
	PermPOCancel             = "po:cancel"
	PermGRNRead              = "grn:read"
	PermGRNWrite             = "grn:write"
	PermGRNPost              = "grn:post"
	PermInventoryRead        = "inventory:read"
	PermInventoryReserve     = "inventory:reserve"
	PermInventoryAdjust      = "inventory:adjust"
	PermInventoryApproveAdj  = "inventory:approve_adjustment"
	PermInventoryReconcile   = "inventory:reconcile"
	PermLedgerRead           = "ledger:read"
	PermBatchesRead          = "batches:read"
	PermBatchesManage        = "batches:manage"
	PermTransfersRead        = "transfers:read"
	PermTransfersWrite       = "transfers:write"
	PermTransfersApprove     = "transfers:approve"
	PermTransfersDispatch    = "transfers:dispatch"
	PermTransfersReceive     = "transfers:receive"
	PermCountsRead           = "counts:read"
	PermCountsWrite          = "counts:write"
	PermCountsPost           = "counts:post"
	PermReordersRead         = "reorders:read"
	PermReordersGenerate     = "reorders:generate"
	PermReordersConvert      = "reorders:convert"
	PermReportsRead          = "reports:read"
	PermReportsExport        = "reports:export"
	PermAdminUsers           = "admin:users"
	PermAdminRoles           = "admin:roles"
	PermAdminAudit           = "admin:audit"
)

var AllPermissions = []PermissionDef{
	{PermDashboardRead, "dashboard", "read", "View executive dashboard and KPI analytics"},
	{PermOrgRead, "org", "read", "View organization profile and settings"},
	{PermOrgManage, "org", "manage", "Update organization profile and inventory settings"},
	{PermBranchesRead, "branches", "read", "View branches and branch inventory overviews"},
	{PermBranchesWrite, "branches", "write", "Create, edit, and activate/deactivate branches"},
	{PermWarehousesRead, "warehouses", "read", "View warehouses and storage locations"},
	{PermWarehousesWrite, "warehouses", "write", "Create and manage warehouses and storage bins"},
	{PermProductsRead, "products", "read", "View products, categories, and units"},
	{PermProductsWrite, "products", "write", "Create, edit, and archive products and categories"},
	{PermProductsImport, "products", "import", "Bulk import products from CSV"},
	{PermProductsExport, "products", "export", "Export product master data"},
	{PermSuppliersRead, "suppliers", "read", "View suppliers and supplier product pricing"},
	{PermSuppliersWrite, "suppliers", "write", "Create and manage suppliers and supplier catalogs"},
	{PermPORead, "po", "read", "View purchase orders"},
	{PermPOWrite, "po", "write", "Create and edit draft purchase orders"},
	{PermPOSubmit, "po", "submit", "Submit purchase orders for approval"},
	{PermPOApprove, "po", "approve", "Approve or reject submitted purchase orders"},
	{PermPOCancel, "po", "cancel", "Cancel or short-close purchase orders"},
	{PermGRNRead, "grn", "read", "View Goods Received Notes"},
	{PermGRNWrite, "grn", "write", "Create and edit draft GRNs"},
	{PermGRNPost, "grn", "post", "Post GRNs to stock ledger and inventory"},
	{PermInventoryRead, "inventory", "read", "View current stock balances and reservations"},
	{PermInventoryReserve, "inventory", "reserve", "Create and release stock reservations"},
	{PermInventoryAdjust, "inventory", "adjust", "Create and submit stock adjustments"},
	{PermInventoryApproveAdj, "inventory", "approve_adjustment", "Approve and post stock adjustments"},
	{PermInventoryReconcile, "inventory", "reconcile", "Run stock ledger to balance reconciliation"},
	{PermLedgerRead, "ledger", "read", "View immutable stock ledger entries"},
	{PermBatchesRead, "batches", "read", "View batches and expiry alerts"},
	{PermBatchesManage, "batches", "manage", "Quarantine, release, recall, or expire batches"},
	{PermTransfersRead, "transfers", "read", "View stock transfers and in-transit inventory"},
	{PermTransfersWrite, "transfers", "write", "Create and submit stock transfers"},
	{PermTransfersApprove, "transfers", "approve", "Approve or reject stock transfers"},
	{PermTransfersDispatch, "transfers", "dispatch", "Dispatch approved stock transfers"},
	{PermTransfersReceive, "transfers", "receive", "Receive stock transfers and record discrepancies"},
	{PermCountsRead, "counts", "read", "View physical stock count sessions"},
	{PermCountsWrite, "counts", "write", "Create count sessions and record physical quantities"},
	{PermCountsPost, "counts", "post", "Post stock count variances to the stock ledger"},
	{PermReordersRead, "reorders", "read", "View reorder suggestions and policies"},
	{PermReordersGenerate, "reorders", "generate", "Generate reorder recommendations and edit policies"},
	{PermReordersConvert, "reorders", "convert", "Convert reorder suggestions into draft purchase orders"},
	{PermReportsRead, "reports", "read", "View operational and valuation reports"},
	{PermReportsExport, "reports", "export", "Export reports as CSV and PDF"},
	{PermAdminUsers, "admin", "users", "Create, edit, activate/deactivate users and branch access"},
	{PermAdminRoles, "admin", "roles", "Manage roles and permission assignments"},
	{PermAdminAudit, "admin", "audit", "View system audit logs"},
}

type RoleTemplate struct {
	Slug        string
	Name        string
	Description string
	Permissions []string
}

func allCodes() []string {
	out := make([]string, len(AllPermissions))
	for i, p := range AllPermissions {
		out[i] = p.Code
	}
	return out
}

func DefaultRoleTemplates() []RoleTemplate {
	all := allCodes()
	return []RoleTemplate{
		{
			Slug:        "super_admin",
			Name:        "Super Administrator",
			Description: "Unrestricted platform administrator across all branches and settings.",
			Permissions: all,
		},
		{
			Slug:        "org_admin",
			Name:        "Organization Administrator",
			Description: "Full organizational access across branches, operations, users, and roles.",
			Permissions: all,
		},
		{
			Slug:        "procurement_manager",
			Name:        "Procurement Manager",
			Description: "Manages suppliers, purchase orders, approvals, GRNs, and reorder replenishment.",
			Permissions: []string{
				PermDashboardRead, PermOrgRead, PermBranchesRead, PermWarehousesRead,
				PermProductsRead, PermProductsExport, PermSuppliersRead, PermSuppliersWrite,
				PermPORead, PermPOWrite, PermPOSubmit, PermPOApprove, PermPOCancel,
				PermGRNRead, PermGRNWrite, PermGRNPost,
				PermInventoryRead, PermLedgerRead, PermBatchesRead,
				PermReordersRead, PermReordersGenerate, PermReordersConvert,
				PermReportsRead, PermReportsExport,
			},
		},
		{
			Slug:        "branch_manager",
			Name:        "Branch Manager",
			Description: "Oversees assigned branches, approvals, transfers, adjustments, counts, and local reports.",
			Permissions: []string{
				PermDashboardRead, PermOrgRead, PermBranchesRead, PermWarehousesRead, PermWarehousesWrite,
				PermProductsRead, PermProductsExport, PermSuppliersRead,
				PermPORead, PermPOWrite, PermPOSubmit, PermPOApprove, PermPOCancel,
				PermGRNRead, PermGRNWrite, PermGRNPost,
				PermInventoryRead, PermInventoryReserve, PermInventoryAdjust, PermInventoryApproveAdj, PermInventoryReconcile,
				PermLedgerRead, PermBatchesRead, PermBatchesManage,
				PermTransfersRead, PermTransfersWrite, PermTransfersApprove, PermTransfersDispatch, PermTransfersReceive,
				PermCountsRead, PermCountsWrite, PermCountsPost,
				PermReordersRead, PermReordersGenerate, PermReordersConvert,
				PermReportsRead, PermReportsExport,
			},
		},
		{
			Slug:        "inventory_manager",
			Name:        "Inventory Manager",
			Description: "Controls product catalog, batches/expiry, stock ledger, adjustments, transfers, and counts.",
			Permissions: []string{
				PermDashboardRead, PermOrgRead, PermBranchesRead, PermWarehousesRead, PermWarehousesWrite,
				PermProductsRead, PermProductsWrite, PermProductsImport, PermProductsExport,
				PermSuppliersRead, PermPORead,
				PermGRNRead, PermGRNWrite, PermGRNPost,
				PermInventoryRead, PermInventoryReserve, PermInventoryAdjust, PermInventoryApproveAdj, PermInventoryReconcile,
				PermLedgerRead, PermBatchesRead, PermBatchesManage,
				PermTransfersRead, PermTransfersWrite, PermTransfersApprove, PermTransfersDispatch, PermTransfersReceive,
				PermCountsRead, PermCountsWrite, PermCountsPost,
				PermReordersRead, PermReordersGenerate,
				PermReportsRead, PermReportsExport,
			},
		},
		{
			Slug:        "inventory_staff",
			Name:        "Inventory Staff",
			Description: "Executes daily warehouse receiving drafts, counts, reservations, and transfer receipts.",
			Permissions: []string{
				PermDashboardRead, PermOrgRead, PermBranchesRead, PermWarehousesRead,
				PermProductsRead, PermSuppliersRead,
				PermPORead, PermPOWrite,
				PermGRNRead, PermGRNWrite,
				PermInventoryRead, PermInventoryReserve, PermInventoryAdjust,
				PermLedgerRead, PermBatchesRead,
				PermTransfersRead, PermTransfersWrite, PermTransfersReceive,
				PermCountsRead, PermCountsWrite,
				PermReordersRead, PermReportsRead,
			},
		},
		{
			Slug:        "auditor",
			Name:        "Auditor / Read-Only User",
			Description: "Read-only inspection of stock balances, ledger, reconciliation, reports, and audit logs.",
			Permissions: []string{
				PermDashboardRead, PermOrgRead, PermBranchesRead, PermWarehousesRead,
				PermProductsRead, PermProductsExport, PermSuppliersRead,
				PermPORead, PermGRNRead,
				PermInventoryRead, PermInventoryReconcile,
				PermLedgerRead, PermBatchesRead, PermTransfersRead, PermCountsRead,
				PermReordersRead, PermReportsRead, PermReportsExport, PermAdminAudit,
			},
		},
	}
}
