/**
 * Permission constants matching the backend PBAC system
 */

export const PERMISSIONS = {
  // Orders
  ORDERS_READ: "orders:read",
  ORDERS_CREATE: "orders:create",
  ORDERS_UPDATE: "orders:update",
  ORDERS_DELETE: "orders:delete",
  ORDERS_PAY: "orders:pay",
  ORDERS_COMPLETE_PRODUCT: "orders:complete-product",

  // Products
  PRODUCTS_READ: "products:read",
  PRODUCTS_CREATE: "products:create",
  PRODUCTS_UPDATE: "products:update",
  PRODUCTS_DELETE: "products:delete",

  // Whole-catalog import (cloud only, admin only)
  CATALOG_IMPORT: "catalog:import",

  // Stock
  STOCK_READ: "stock:read",
  STOCK_CREATE: "stock:create",
  STOCK_UPDATE: "stock:update",
  STOCK_DELETE: "stock:delete",

  // Invoices
  INVOICES_READ: "invoices:read",
  INVOICES_CREATE: "invoices:create",
  INVOICES_EXPORT: "invoices:export",

  // Invoice notes (cloud only)
  INVOICE_NOTES_READ: "invoice-notes:read",
  INVOICE_NOTES_CREATE: "invoice-notes:create",

  // Commands
  COMMANDS_READ: "commands:read",
  COMMANDS_UPDATE: "commands:update",

  // Bill Owners
  BILL_OWNERS_READ: "bill-owners:read",

  // Suppliers
  SUPPLIERS_READ: "suppliers:read",
  SUPPLIERS_CREATE: "suppliers:create",
  SUPPLIERS_UPDATE: "suppliers:update",
  SUPPLIERS_DELETE: "suppliers:delete",

  // Supplier Catalog
  SUPPLIER_CATALOG_READ: "supplier-catalog:read",
  SUPPLIER_CATALOG_CREATE: "supplier-catalog:create",
  SUPPLIER_CATALOG_UPDATE: "supplier-catalog:update",
  SUPPLIER_CATALOG_DELETE: "supplier-catalog:delete",

  // Purchase Entries
  PURCHASE_ENTRIES_READ: "purchase-entries:read",
  PURCHASE_ENTRIES_CREATE: "purchase-entries:create",
  PURCHASE_ENTRIES_UPLOAD: "purchase-entries:upload",
  PURCHASE_ENTRIES_EXPORT: "purchase-entries:export",

  // Expense Categories
  EXPENSE_CATEGORIES_READ: "expense-categories:read",
  EXPENSE_CATEGORIES_CREATE: "expense-categories:create",
  EXPENSE_CATEGORIES_UPDATE: "expense-categories:update",

  // Expenses
  EXPENSES_READ: "expenses:read",
  EXPENSES_CREATE: "expenses:create",
  EXPENSES_UPDATE: "expenses:update",
  EXPENSES_DELETE: "expenses:delete",
  EXPENSES_UPLOAD: "expenses:upload",
  EXPENSES_EXPORT: "expenses:export",

  // Support Documents
  SUPPORT_DOCUMENTS_READ: "support-documents:read",
  SUPPORT_DOCUMENTS_CREATE: "support-documents:create",
  SUPPORT_DOCUMENTS_EXPORT: "support-documents:export",

  // Financial
  FINANCIAL_SUMMARY_READ: "financial:read",

  // Users
  USERS_READ: "users:read",
  USERS_CREATE: "users:create",
  USERS_UPDATE: "users:update",
  USERS_DELETE: "users:delete",

  // Delivery Zones (cloud only)
  DELIVERY_ZONES_READ: "delivery-zones:read",
  DELIVERY_ZONES_MANAGE: "delivery-zones:manage",

  // Delivery tracking (cloud only): the dashboard, every transition, and the courier's own
  DELIVERIES_READ: "deliveries:read",
  DELIVERIES_MANAGE: "deliveries:manage",
  DELIVERIES_CARRY: "deliveries:carry",

  // Ordering availability (cloud only): pause switch and hours are granted apart
  ORDERING_READ: "ordering:read",
  ORDERING_PAUSE: "ordering:pause",
  ORDERING_MANAGE: "ordering:manage",

  // Reservations (cloud only)
  RESERVATIONS_READ: "reservations:read",
  RESERVATIONS_MANAGE: "reservations:manage",
  SETTINGS_RESERVATIONS_UPDATE: "settings:reservations:update",

  // Provider credentials (cloud only, admin only)
  INTEGRATIONS_READ: "integrations:read",
  INTEGRATIONS_MANAGE: "integrations:manage",

  // Organization API keys (cloud only, admin only)
  API_KEYS_MANAGE: "api_keys:manage",

  // Staff notifications (cloud only; managers read, admins manage)
  NOTIFICATION_CHANNELS_READ: "notification-channels:read",
  NOTIFICATION_CHANNELS_MANAGE: "notification-channels:manage",

  // Edge appliance
  EDGE_UPDATE: "edge:update",
  // Box enrollment (cloud only, admin only)
  EDGE_ENROLL: "edge:enroll",

  // The organization's own subscription (cloud only, admin only)
  BILLING_MANAGE: "billing:manage",

  // SSE (Real-time)
  SSE_COMMANDS_READ: "sse:commands:read",
  SSE_COMMAND_ITEMS_READ: "sse:command-items:read",
} as const;

export type Permission = (typeof PERMISSIONS)[keyof typeof PERMISSIONS];
