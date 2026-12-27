import { Product } from "./product";
import type { Channel } from "./reservation";
import { OpenBillProductStatus, OrderType } from "./commandItem";

// Table/Customer related types
export interface Table {
  ID: string;
  Number: number;
  Status: "available" | "occupied" | "reserved";
  CreatedAt: string;
  UpdatedAt: string;
  DeletedAt?: string | null;
}

export interface CreateTableRequest {
  Number: number;
}

export interface TableResponse {
  table: Table;
}

export interface TableListResponse {
  tables: Table[];
  total?: number;
}

export interface OpenBillUser {
  id: string;
  user_name: string;
  name: string;
}

// Open Bill types (new system)
export interface OpenBill {
  id: string;
  temporal_identifier: string;
  descriptor?: string | null;
  created_by?: OpenBillUser;
  total_amount: string;
  created_at: string;
  updated_at: string;
  deleted_at?: string | null;
  order_type?: OrderType;
  customer_name?: string | null;
  customer_phone?: string | null;
  origin?: { channel?: Channel };
  delivery_address?: string | null;
  delivery_lat?: string | null;
  delivery_lng?: string | null;
  delivery_zone_id?: string | null;
  delivery_map_url?: string | null;
  /** The zone's fee when a delivery was created, ICO included; already in total_amount. */
  delivery_fee?: string | null;
  delivery_fee_base?: string | null;
  delivery_fee_ico?: string | null;
  /** The zone's ICO rate when the order was created, a fraction ("0.08" = 8%). */
  delivery_fee_ico_rate?: string | null;
  /** How an agent order is paid; absent on staff and dine-in orders. */
  payment_strategy?: "manual" | "wompi" | null;
  /** Manual orders only: when the order is cancelled if still unpaid. */
  payment_expires_at?: string | null;
  /** Manual orders only: set while staff check the payment. */
  payment_review_started_at?: string | null;
}

// The choice a line took for one slot of a plate, with the names as they were when it was taken.
export interface LineChoice {
  slot_id: string;
  slot_name: string;
  choice_id: string;
  choice_name: string;
  is_exception?: boolean;
}

export interface OpenBillProduct {
  open_bill_product_id: string;
  product: Product;
  quantity: number;
  notes?: string | null;
  status: OpenBillProductStatus;
  // One per slot for a plate with option slots; absent otherwise.
  choices?: LineChoice[];
  /**
   * When this line item was created (ISO 8601). The backend records it (it's in
   * the kitchen SSE feed, `OpenBillProductFromSSE.created_at`); when GET
   * /orders/:id includes it, the order editor uses it to lock old items after a
   * grace window. Optional because responses may omit it.
   */
  created_at?: string;
  /** Name of the user who added this line item. Empty string when omitted. */
  created_by_name?: string;
}

export interface OpenBillWithProducts extends OpenBill {
  products: OpenBillProduct[];
}

export interface OpenBillListResponse {
  open_bills: OpenBill[];
  total?: number;
}

// Device ticket printing (edge node only — POST /api/device/print)
export interface PrintTicketRequest {
  open_bill_id: string;
  copies?: number;
}

export interface PrintTicketResponse {
  printed: boolean;
}

// Order Product Item for creating orders
export interface OrderProductItem {
  open_bill_product_id: string;
  product_id: string;
  quantity: number;
  notes?: string | null;
  // Choice ids for a plate with option slots, at most one per slot.
  choices?: string[];
}

// New Create Order Request matching backend
export interface CreateOrderRequest {
  open_bill_id: string;
  temporal_identifier: string;
  descriptor?: string | null;
  products: OrderProductItem[];
  /** Omitted for dine-in, so the box and dine-in payloads stay as they were. */
  order_type?: OrderType;
  customer_name?: string;
  customer_phone?: string;
  delivery_address?: string;
  /** Decimal degrees as strings, up to 6 decimals. */
  delivery_lat?: string;
  delivery_lng?: string;
}

// Update Order Request
export interface UpdateOrderRequest {
  temporal_identifier?: string;
  descriptor?: string | null;
  products: OrderProductItem[];
}

// Order Item types (legacy)
export interface OrderItem {
  ProductID: string;
  ProductName: string;
  ProductImage?: string;
  Quantity: number;
  UnitPrice: number;
  Comment?: string;
}

export interface OrderItemWithProduct extends OrderItem {
  Product: {
    ID: string;
    Name: string;
    Image?: string;
    Price: number;
    VAT: number;
  };
}

// Order types (legacy)
export interface Order {
  ID: string;
  TableID: string;
  TableNumber: number;
  Status:
    | "pending"
    | "confirmed"
    | "preparing"
    | "ready"
    | "delivered"
    | "cancelled";
  Items: OrderItemWithProduct[];
  TotalAmount: number;
  CreatedAt: string;
  UpdatedAt: string;
  DeletedAt?: string | null;
}

export interface CreateOrderResponse {
  order: Order;
  message?: string;
}

export interface OrderResponse {
  order: Order;
}

export interface OrderListResponse {
  orders: Order[];
  total?: number;
}

// Product search types
export interface ProductSearchResponse {
  products: Array<{
    ID: string;
    Name: string;
    Category: string;
    Price: number;
    VAT: number;
    Image?: string;
  }>;
  total?: number;
}
