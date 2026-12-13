package permissions

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetPermissionsForRoles_SingleRole(t *testing.T) {
	tests := []struct {
		name               string
		roleID             int
		expectedContains   []Permission
		expectedNotContain []Permission
	}{
		{
			name:               "Server permissions",
			roleID:             RoleServer,
			expectedContains:   []Permission{OrdersRead, OrdersCreate, ProductsRead, CommandsRead},
			expectedNotContain: []Permission{ExpensesRead, SuppliersCreate, StockCreate},
		},
		{
			name:               "Cooker permissions",
			roleID:             RoleCooker,
			expectedContains:   []Permission{OrdersRead, ProductsRead, CommandsRead, CommandsUpdate},
			expectedNotContain: []Permission{OrdersCreate, ExpensesRead, SuppliersCreate},
		},
		{
			name:               "Accountant permissions",
			roleID:             RoleAccountant,
			expectedContains:   []Permission{ExpensesRead, ExpensesCreate, PurchaseEntriesRead, InvoicesRead},
			expectedNotContain: []Permission{OrdersCreate, ProductsCreate, SuppliersCreate},
		},
		{
			name:               "Manager permissions",
			roleID:             RoleManager,
			expectedContains:   []Permission{OrdersRead, OrdersCreate, ProductsCreate, ExpensesRead, SuppliersRead, EdgeUpdate},
			expectedNotContain: []Permission{UsersCreate},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			perms := GetPermissionsForRoles([]int{tt.roleID})

			for _, expected := range tt.expectedContains {
				assert.Contains(t, perms, expected, "Role %d should have permission %s", tt.roleID, expected)
			}

			for _, notExpected := range tt.expectedNotContain {
				assert.NotContains(t, perms, notExpected, "Role %d should NOT have permission %s", tt.roleID, notExpected)
			}
		})
	}
}

func TestGetPermissionsForRoles_Admin(t *testing.T) {
	perms := GetPermissionsForRoles([]int{RoleAdmin})
	allPerms := AllPermissions()

	assert.Len(t, perms, len(allPerms), "Admin should have all permissions")
}

func TestGetPermissionsForRoles_MultipleRoles(t *testing.T) {
	perms := GetPermissionsForRoles([]int{RoleServer, RoleAccountant})

	assert.Contains(t, perms, OrdersRead, "Should have server permission")
	assert.Contains(t, perms, OrdersCreate, "Should have server permission")
	assert.Contains(t, perms, ExpensesRead, "Should have accountant permission")
	assert.Contains(t, perms, PurchaseEntriesCreate, "Should have accountant permission")
}

func TestGetPermissionsForRoles_UnknownRole(t *testing.T) {
	perms := GetPermissionsForRoles([]int{999})

	assert.Empty(t, perms, "Unknown role should return empty permissions")
}

func TestGetPermissionsForRoles_EmptyRoles(t *testing.T) {
	perms := GetPermissionsForRoles([]int{})

	assert.Empty(t, perms, "Empty roles should return empty permissions")
}

func TestGetPermissionsForRoles_UniquePermissions(t *testing.T) {
	perms := GetPermissionsForRoles([]int{RoleServer, RoleManager})

	permSet := make(map[Permission]bool)
	for _, p := range perms {
		assert.False(t, permSet[p], "Permission %s should not be duplicated", p)
		permSet[p] = true
	}
}

func TestHasPermission_Success(t *testing.T) {
	tests := []struct {
		name       string
		roleIDs    []int
		permission Permission
		expected   bool
	}{
		{
			name:       "Server has OrdersRead",
			roleIDs:    []int{RoleServer},
			permission: OrdersRead,
			expected:   true,
		},
		{
			name:       "Server does not have ExpensesRead",
			roleIDs:    []int{RoleServer},
			permission: ExpensesRead,
			expected:   false,
		},
		{
			name:       "Admin has ExpensesDelete",
			roleIDs:    []int{RoleAdmin},
			permission: ExpensesDelete,
			expected:   true,
		},
		{
			name:       "Multiple roles - one has permission",
			roleIDs:    []int{RoleCooker, RoleAccountant},
			permission: ExpensesRead,
			expected:   true,
		},
		{
			name:       "Empty roles",
			roleIDs:    []int{},
			permission: OrdersRead,
			expected:   false,
		},
		{
			name:       "Unknown role",
			roleIDs:    []int{999},
			permission: OrdersRead,
			expected:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := HasPermission(tt.roleIDs, tt.permission)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestHasAnyPermission(t *testing.T) {
	tests := []struct {
		name        string
		roleIDs     []int
		permissions []Permission
		expected    bool
	}{
		{
			name:        "Has first permission",
			roleIDs:     []int{RoleServer},
			permissions: []Permission{OrdersRead, ExpensesRead},
			expected:    true,
		},
		{
			name:        "Has second permission",
			roleIDs:     []int{RoleAccountant},
			permissions: []Permission{OrdersCreate, ExpensesRead},
			expected:    true,
		},
		{
			name:        "Has none of the permissions",
			roleIDs:     []int{RoleCooker},
			permissions: []Permission{ExpensesCreate, SuppliersCreate},
			expected:    false,
		},
		{
			name:        "Empty permissions list",
			roleIDs:     []int{RoleAdmin},
			permissions: []Permission{},
			expected:    false,
		},
		{
			name:        "Empty roles",
			roleIDs:     []int{},
			permissions: []Permission{OrdersRead},
			expected:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := HasAnyPermission(tt.roleIDs, tt.permissions)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestRoleConstants(t *testing.T) {
	assert.Equal(t, 1, RoleServer)
	assert.Equal(t, 2, RoleAdmin)
	assert.Equal(t, 3, RoleManager)
	assert.Equal(t, 4, RoleCooker)
	assert.Equal(t, 5, RoleAccountant)
	assert.Equal(t, 6, RoleAgent)
	assert.Equal(t, 7, RoleCourier)
}

// TestOrdersCompleteProductPermission verifies the kitchen preparation flow:
// cookers, managers and admins can complete/in-progress products; servers and
// accountants cannot. Cancelling still requires orders:update (not held by cookers).
func TestOrdersCompleteProductPermission(t *testing.T) {
	assert.True(t, HasPermission([]int{RoleCooker}, OrdersCompleteProduct), "cooker should be able to complete/in-progress products")
	assert.True(t, HasPermission([]int{RoleManager}, OrdersCompleteProduct), "manager should be able to complete/in-progress products")
	assert.True(t, HasPermission([]int{RoleAdmin}, OrdersCompleteProduct), "admin should be able to complete/in-progress products")
	assert.False(t, HasPermission([]int{RoleServer}, OrdersCompleteProduct), "server should NOT have the complete-product permission")
	assert.False(t, HasPermission([]int{RoleAccountant}, OrdersCompleteProduct), "accountant should NOT have the complete-product permission")

	// Cancelling a product stays on orders:update.
	assert.False(t, HasPermission([]int{RoleCooker}, OrdersUpdate), "cooker should NOT be able to cancel (orders:update)")
	assert.True(t, HasPermission([]int{RoleServer}, OrdersUpdate), "server should be able to cancel (orders:update)")
}

func TestGetPermissionsForRoles_Agent(t *testing.T) {
	perms := GetPermissionsForRoles([]int{RoleAgent})

	assert.ElementsMatch(t, []Permission{
		ProductsRead, OrdersRead, OrdersCreate, OrdersUpdate, OrdersDelete, OrderingRead,
		ReservationsRead, ReservationsCreate,
	}, perms)
	for _, forbidden := range []Permission{
		OrdersPay, OrdersCompleteProduct, DeliveryZonesManage, DeliveryZonesRead, ProductsCreate, StockCreate,
		ReservationsManage, SettingsReservationsUpdate,
	} {
		assert.NotContains(t, perms, forbidden)
	}
}

func TestGetPermissionsForRoles_DeliveryZonesManagedByAdminAndManager(t *testing.T) {
	for _, role := range []int{RoleAdmin, RoleManager} {
		perms := GetPermissionsForRoles([]int{role})
		assert.Contains(t, perms, DeliveryZonesRead, "role %d", role)
		assert.Contains(t, perms, DeliveryZonesManage, "role %d", role)
	}
	for _, role := range []int{RoleServer, RoleCooker, RoleAccountant, RoleAgent} {
		assert.NotContains(t, GetPermissionsForRoles([]int{role}), DeliveryZonesManage, "role %d", role)
	}
}

func TestGetPermissionsForRoles_OrderingGrants(t *testing.T) {
	tests := []struct {
		name    string
		roleID  int
		granted []Permission
		denied  []Permission
	}{
		{name: "admin", roleID: RoleAdmin, granted: []Permission{OrderingRead, OrderingPause, OrderingManage}},
		{name: "manager", roleID: RoleManager, granted: []Permission{OrderingRead, OrderingPause, OrderingManage}},
		{name: "accountant", roleID: RoleAccountant, granted: []Permission{OrderingRead}, denied: []Permission{OrderingPause, OrderingManage}},
		{name: "agent", roleID: RoleAgent, granted: []Permission{OrderingRead}, denied: []Permission{OrderingPause, OrderingManage}},
		{name: "server", roleID: RoleServer, denied: []Permission{OrderingRead, OrderingPause, OrderingManage}},
		{name: "cooker", roleID: RoleCooker, denied: []Permission{OrderingRead, OrderingPause, OrderingManage}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			perms := GetPermissionsForRoles([]int{tt.roleID})
			for _, p := range tt.granted {
				assert.Contains(t, perms, p)
			}
			for _, p := range tt.denied {
				assert.NotContains(t, perms, p)
			}
		})
	}
}

func TestGetPermissionsForRoles_ReservationGrants(t *testing.T) {
	tests := []struct {
		name    string
		roleID  int
		granted []Permission
		denied  []Permission
	}{
		{name: "admin", roleID: RoleAdmin, granted: []Permission{ReservationsRead, ReservationsCreate, ReservationsManage, SettingsReservationsUpdate}},
		{name: "manager", roleID: RoleManager, granted: []Permission{ReservationsRead, ReservationsManage, SettingsReservationsUpdate}, denied: []Permission{ReservationsCreate}},
		{name: "agent", roleID: RoleAgent, granted: []Permission{ReservationsRead, ReservationsCreate}, denied: []Permission{ReservationsManage, SettingsReservationsUpdate}},
		{name: "accountant", roleID: RoleAccountant, denied: []Permission{ReservationsRead, ReservationsManage, SettingsReservationsUpdate}},
		{name: "server", roleID: RoleServer, denied: []Permission{ReservationsRead, ReservationsManage, SettingsReservationsUpdate}},
		{name: "cooker", roleID: RoleCooker, denied: []Permission{ReservationsRead, ReservationsManage, SettingsReservationsUpdate}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			perms := GetPermissionsForRoles([]int{tt.roleID})
			for _, p := range tt.granted {
				assert.Contains(t, perms, p)
			}
			for _, p := range tt.denied {
				assert.NotContains(t, perms, p)
			}
		})
	}
}

func TestIsAgentOnly(t *testing.T) {
	assert.True(t, IsAgentOnly([]int{RoleAgent}))
	assert.True(t, IsAgentOnly([]int{RoleAgent, RoleAgent}))
	assert.False(t, IsAgentOnly([]int{RoleAgent, RoleServer}), "a staff role lifts the agent's scope")
	assert.False(t, IsAgentOnly([]int{RoleManager}))
	assert.False(t, IsAgentOnly(nil), "no roles is not the agent")
}

func TestHasCloudRole(t *testing.T) {
	tests := []struct {
		name    string
		roleIDs []int
		want    bool
	}{
		{name: "admin", roleIDs: []int{RoleAdmin}, want: true},
		{name: "manager", roleIDs: []int{RoleManager}, want: true},
		{name: "accountant", roleIDs: []int{RoleAccountant}, want: true},
		{name: "agent", roleIDs: []int{RoleAgent}, want: true},
		{name: "courier", roleIDs: []int{RoleCourier}, want: true},
		{name: "server", roleIDs: []int{RoleServer}, want: false},
		{name: "cooker", roleIDs: []int{RoleCooker}, want: false},
		{name: "floor roles only", roleIDs: []int{RoleServer, RoleCooker}, want: false},
		{name: "floor and cloud role", roleIDs: []int{RoleServer, RoleManager}, want: true},
		{name: "no roles", roleIDs: nil, want: false},
		{name: "unknown role", roleIDs: []int{99}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, HasCloudRole(tt.roleIDs))
		})
	}
}

func TestGetPermissionsForRoles_NotificationChannelsManagedByAdminReadByManager(t *testing.T) {
	admin := GetPermissionsForRoles([]int{RoleAdmin})
	assert.Contains(t, admin, NotificationChannelsRead)
	assert.Contains(t, admin, NotificationChannelsManage)

	manager := GetPermissionsForRoles([]int{RoleManager})
	assert.Contains(t, manager, NotificationChannelsRead)
	assert.NotContains(t, manager, NotificationChannelsManage)

	for _, role := range []int{RoleServer, RoleCooker, RoleAccountant, RoleAgent} {
		perms := GetPermissionsForRoles([]int{role})
		assert.NotContains(t, perms, NotificationChannelsRead, "role %d", role)
		assert.NotContains(t, perms, NotificationChannelsManage, "role %d", role)
	}
}

func TestGetPermissionsForRoles_IntegrationsOnlyForAdmin(t *testing.T) {
	admin := GetPermissionsForRoles([]int{RoleAdmin})
	assert.Contains(t, admin, IntegrationsRead)
	assert.Contains(t, admin, IntegrationsManage)
	for _, role := range []int{RoleManager, RoleServer, RoleCooker, RoleAccountant, RoleAgent} {
		perms := GetPermissionsForRoles([]int{role})
		assert.NotContains(t, perms, IntegrationsRead, "role %d", role)
		assert.NotContains(t, perms, IntegrationsManage, "role %d", role)
	}
}

func TestGetPermissionsForRoles_APIKeysManageOnlyForAdmin(t *testing.T) {
	assert.Contains(t, GetPermissionsForRoles([]int{RoleAdmin}), APIKeysManage)
	for _, role := range []int{RoleManager, RoleServer, RoleCooker, RoleAccountant, RoleAgent, RoleCourier} {
		assert.NotContains(t, GetPermissionsForRoles([]int{role}), APIKeysManage, "role %d", role)
	}
}

func TestGetPermissionsForRoles_DeliveryGrants(t *testing.T) {
	for _, role := range []int{RoleAdmin, RoleManager} {
		perms := GetPermissionsForRoles([]int{role})
		assert.Contains(t, perms, DeliveriesRead, "role %d", role)
		assert.Contains(t, perms, DeliveriesManage, "role %d", role)
	}
	assert.NotContains(t, GetPermissionsForRoles([]int{RoleManager}), DeliveriesCarry)
	for _, role := range []int{RoleServer, RoleCooker, RoleAccountant, RoleAgent} {
		perms := GetPermissionsForRoles([]int{role})
		for _, p := range []Permission{DeliveriesRead, DeliveriesManage, DeliveriesCarry} {
			assert.NotContains(t, perms, p, "role %d", role)
		}
	}
}

func TestGetPermissionsForRoles_CourierOnlyCarries(t *testing.T) {
	assert.ElementsMatch(t, []Permission{DeliveriesCarry}, GetPermissionsForRoles([]int{RoleCourier}))
}

func TestGetPermissionsForRoles_EdgeEnrollOnlyForAdmin(t *testing.T) {
	assert.Contains(t, GetPermissionsForRoles([]int{RoleAdmin}), EdgeEnroll)
	for _, role := range []int{RoleManager, RoleAgent} {
		assert.NotContains(t, GetPermissionsForRoles([]int{role}), EdgeEnroll, "role %d", role)
	}
}

func TestRequiresEmail(t *testing.T) {
	assert.True(t, RequiresEmail([]int{RoleAdmin}))
	assert.True(t, RequiresEmail([]int{RoleAccountant}))
	assert.True(t, RequiresEmail([]int{RoleAgent}))
	assert.True(t, RequiresEmail([]int{RoleCourier}))
	assert.True(t, RequiresEmail([]int{RoleManager, RoleCourier}))
	assert.False(t, RequiresEmail([]int{RoleManager}))
	assert.False(t, RequiresEmail([]int{RoleServer, RoleCooker}))
	assert.False(t, RequiresEmail(nil))
}

func TestGetPermissionsForRoles_CatalogImportOnlyForAdmin(t *testing.T) {
	assert.Contains(t, GetPermissionsForRoles([]int{RoleAdmin}), CatalogImport)
	for _, role := range []int{RoleManager, RoleCooker, RoleAccountant, RoleServer, RoleAgent, RoleCourier} {
		assert.NotContains(t, GetPermissionsForRoles([]int{role}), CatalogImport, "role %d", role)
	}
}

func TestInvoiceNotesPermissions_ByRole(t *testing.T) {
	tests := []struct {
		name   string
		roleID int
		read   bool
		create bool
	}{
		{"Admin", RoleAdmin, true, true},
		{"Manager", RoleManager, true, false},
		{"Accountant", RoleAccountant, true, false},
		{"Server", RoleServer, false, false},
		{"Cooker", RoleCooker, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			perms := GetPermissionsForRoles([]int{tt.roleID})

			assert.Equal(t, tt.read, HasPermission([]int{tt.roleID}, InvoiceNotesRead))
			assert.Equal(t, tt.create, HasPermission([]int{tt.roleID}, InvoiceNotesCreate))
			assert.Equal(t, tt.read, containsPermission(perms, InvoiceNotesRead))
			assert.Equal(t, tt.create, containsPermission(perms, InvoiceNotesCreate))
		})
	}
}

func containsPermission(perms []Permission, want Permission) bool {
	for _, p := range perms {
		if p == want {
			return true
		}
	}
	return false
}
