package permissions

// Role constants matching database IDs from migration 000014
const (
	RoleServer     = 1
	RoleAdmin      = 2
	RoleManager    = 3
	RoleCooker     = 4
	RoleAccountant = 5
	// RoleAgent is the customer-facing WhatsApp agent's service user (migration 000063).
	RoleAgent = 6
	// RoleCourier carries delivery orders: claims ready ones and reports its own (migration 000089).
	RoleCourier = 7
)

// CloudRoles are the roles that may sign in to the cloud; floor roles sign in only on an edge
// box. Agent is here only for the integration stopgap (service users on email + password).
var CloudRoles = []int{RoleAdmin, RoleManager, RoleAccountant, RoleAgent, RoleCourier}

func HasCloudRole(roleIDs []int) bool {
	for _, roleID := range roleIDs {
		for _, cloudRole := range CloudRoles {
			if roleID == cloudRole {
				return true
			}
		}
	}
	return false
}

// EmailRequiredRoles need an email. A manager may go without one: a box-only manager, like the
// box user created at signup, who signs in only on the edge.
var EmailRequiredRoles = []int{RoleAdmin, RoleAccountant, RoleAgent, RoleCourier}

func RequiresEmail(roleIDs []int) bool {
	for _, roleID := range roleIDs {
		for _, required := range EmailRequiredRoles {
			if roleID == required {
				return true
			}
		}
	}
	return false
}

// RolePermissions maps role IDs to their permissions
var RolePermissions = map[int][]Permission{
	RoleServer: {
		// Orders - can view and create orders
		OrdersRead, OrdersCreate, OrdersUpdate,
		// Products - can view products
		ProductsRead,
		// Commands - can view and update commands
		CommandsRead, CommandsUpdate,
		// Bill Owners - can view
		BillOwnersRead,
		// SSE - can receive real-time updates
		SSECommandsRead, SSECommandItemsRead,
	},
	RoleAdmin: AllPermissions(),
	RoleManager: {
		// Orders - full access
		OrdersRead, OrdersCreate, OrdersUpdate, OrdersDelete, OrdersPay, OrdersCompleteProduct,
		// Products - full access
		ProductsRead, ProductsCreate, ProductsUpdate, ProductsDelete,
		// Stock - full access
		StockRead, StockCreate, StockUpdate, StockDelete,
		// Invoices - full access
		InvoicesRead, InvoicesCreate, InvoicesExport,
		// Invoice notes - can view; only admins issue a fiscal correction
		InvoiceNotesRead,
		// Commands - full access
		CommandsRead, CommandsUpdate,
		// Bill Owners - can view
		BillOwnersRead,
		// Suppliers - full access
		SuppliersRead, SuppliersCreate, SuppliersUpdate, SuppliersDelete,
		// Supplier Catalog - full access
		SupplierCatalogRead, SupplierCatalogCreate, SupplierCatalogUpdate, SupplierCatalogDelete,
		// Purchase Entries - full access
		PurchaseEntriesRead, PurchaseEntriesCreate, PurchaseEntriesUpload,
		// Expense Categories - full access
		ExpenseCategoriesRead, ExpenseCategoriesCreate, ExpenseCategoriesUpdate,
		// Expenses - full access
		ExpensesRead, ExpensesCreate, ExpensesUpdate, ExpensesDelete, ExpensesUpload,
		// Users - can view
		UsersRead,
		// Delivery Zones - full access
		DeliveryZonesRead, DeliveryZonesManage,
		// Deliveries - the dashboard and every transition, never carrying as a courier
		DeliveriesRead, DeliveriesManage,
		// Notification Channels - read only; a webhook is a credential, so only admins change them
		NotificationChannelsRead,
		// Ordering - full access
		OrderingRead, OrderingPause, OrderingManage,
		// Reservations - manage, never create requests on the agent's behalf
		ReservationsRead, ReservationsManage, SettingsReservationsUpdate,
		// Edge appliance - the box usually runs logged in as a manager
		EdgeUpdate,
		// SSE - can receive real-time updates
		SSECommandsRead, SSECommandItemsRead,
	},
	RoleCooker: {
		// Orders - can view orders and update product prep status (in-progress / completed)
		OrdersRead, OrdersCompleteProduct,
		// Products - can view products
		ProductsRead,
		// Commands - can view and update commands (mark as done)
		CommandsRead, CommandsUpdate,
		// SSE - can receive real-time updates
		SSECommandsRead, SSECommandItemsRead,
	},
	RoleAccountant: {
		// Invoices - can view and export
		InvoicesRead, InvoicesExport,
		// Invoice notes - can view
		InvoiceNotesRead,
		// Suppliers - can view
		SuppliersRead,
		// Purchase Entries - full access
		PurchaseEntriesRead, PurchaseEntriesCreate, PurchaseEntriesUpload,
		// Expense Categories - can view and create
		ExpenseCategoriesRead, ExpenseCategoriesCreate, ExpenseCategoriesUpdate,
		// Expenses - full access
		ExpensesRead, ExpensesCreate, ExpensesUpdate, ExpensesDelete, ExpensesUpload,
		// Ordering - can view
		OrderingRead,
	},
	// Takes, changes and cancels orders and reservation requests, never money, kitchen states,
	// the catalog or a reservation's confirmation.
	RoleAgent: {
		ProductsRead, OrdersRead, OrdersCreate, OrdersUpdate, OrdersDelete, OrderingRead,
		ReservationsRead, ReservationsCreate,
	},
	RoleCourier: {DeliveriesCarry},
}

// GetPermissionsForRoles returns unique permissions for given role IDs
func GetPermissionsForRoles(roleIDs []int) []Permission {
	permissionSet := make(map[Permission]bool)
	for _, roleID := range roleIDs {
		if perms, ok := RolePermissions[roleID]; ok {
			for _, perm := range perms {
				permissionSet[perm] = true
			}
		}
	}

	result := make([]Permission, 0, len(permissionSet))
	for perm := range permissionSet {
		result = append(result, perm)
	}
	return result
}

// HasPermission checks if the given roles have a specific permission
func HasPermission(roleIDs []int, required Permission) bool {
	for _, roleID := range roleIDs {
		if perms, ok := RolePermissions[roleID]; ok {
			for _, perm := range perms {
				if perm == required {
					return true
				}
			}
		}
	}
	return false
}

// IsAgentOnly reports whether the caller acts solely as the customer-facing agent, which is
// scoped to its own takeaway and delivery orders on top of its permissions.
func IsAgentOnly(roleIDs []int) bool {
	if len(roleIDs) == 0 {
		return false
	}
	for _, roleID := range roleIDs {
		if roleID != RoleAgent {
			return false
		}
	}
	return true
}

// HasAnyPermission checks if the given roles have at least one of the required permissions
func HasAnyPermission(roleIDs []int, required []Permission) bool {
	for _, perm := range required {
		if HasPermission(roleIDs, perm) {
			return true
		}
	}
	return false
}
