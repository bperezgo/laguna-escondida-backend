"use client";

import { useState, useEffect, useMemo, useRef, useCallback } from "react";
import { productsApi } from "@/lib/api/products";
import { updateOrder } from "@/lib/api/orders";
import { recipeApi } from "@/lib/api/recipe";
import { printTicket } from "@/lib/api/device";
import { generateInvoicePrintHTML } from "@/lib/templates/invoicePrint";
import { PermissionGate } from "@/components/permissions";
import { PERMISSIONS, usePermissions } from "@/lib/permissions";
import { canOverrideItemLock, isItemPastGrace } from "@/lib/orders/itemLock";
import { fuzzyFilter } from "@/lib/search/fuzzy";
import { Button, Input, Textarea } from "@/components/ui";
import ReceiptFooter from "./ReceiptFooter";
import {
  ProductCard,
  OrderLineItem,
  CategoryPills,
  sendIcon,
  isWeighedProduct,
} from "./orderTakingParts";
import type { Product, PlateOptionSlot } from "@/types/product";
import { choicesPayload, selectChoice } from "@/lib/orders/lineChoices";
import type { OpenBillWithProducts, OrderProductItem } from "@/types/order";
import type { OpenBillProductStatus } from "@/types/commandItem";
import { formatDateTime, formatMoney } from "@/lib/format";
import { deliveryFeeLabel, feeAmount } from "@/lib/deliveryZones/fee";
import {
  exitWarningCopy,
  needsExitWarning,
  orderSignature,
} from "@/lib/orders/unsavedChanges";
import UnsavedChangesModal from "./UnsavedChangesModal";

interface EditOrderFormProps {
  openBill: OpenBillWithProducts;
  onClose: () => void;
  onSuccess: () => void;
  onPayClick?: () => void;
  onRemoveClick?: () => void;
}

interface ProductWithQuantity {
  lineItemId: string;
  openBillProductId: string;
  product: Product;
  quantity: number;
  notes: string;
  status?: OpenBillProductStatus;
  /**
   * The item's own creation time (ISO 8601), for persisted items only. Left
   * undefined for items the waitress adds in the current session — those are
   * always freely editable. Drives the 5-minute edit lock.
   */
  createdAt?: string;
  /**
   * Name of the staff member who added this line. Only populated when different
   * from the order creator — the modal shows it as contextual info.
   */
  createdByName?: string;
  // Choice ids for a plate with option slots, hydrated from the saved line's choices.
  choices: string[];
}

export default function EditOrderForm({
  openBill,
  onClose,
  onSuccess,
  onPayClick,
  onRemoveClick,
}: EditOrderFormProps) {
  const printRef = useRef<HTMLDivElement>(null);
  const [descriptor, setDescriptor] = useState(openBill.descriptor || "");
  const [temporalIdentifier, setTemporalIdentifier] = useState(
    openBill.temporal_identifier,
  );
  const [isEditingTitle, setIsEditingTitle] = useState(false);
  const [isPrinting, setIsPrinting] = useState(false);
  const [products, setProducts] = useState<Product[]>([]);
  const [selectedProducts, setSelectedProducts] = useState<
    Map<string, ProductWithQuantity>
  >(new Map());
  const [searchQuery, setSearchQuery] = useState("");
  const [activeCategory, setActiveCategory] = useState<string>("all");
  const [isLoading, setIsLoading] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [lineItemCounter, setLineItemCounter] = useState(0);
  // Fingerprint of the order as last saved (or as loaded). `null` until the
  // products finish loading so the button stays gray during the initial fetch.
  const [baselineSignature, setBaselineSignature] = useState<string | null>(
    null,
  );
  // Bumping `focusNonce` re-fires a weighed line's focus effect; `focusLineItemId`
  // says which line to focus. Set when a weighed product is (re)tapped in the menu.
  const [focusNonce, setFocusNonce] = useState(0);
  const [focusLineItemId, setFocusLineItemId] = useState<string | null>(null);
  // product_id -> its option slots (empty array = no slots, or a fetch that
  // failed). Cached so a product on several lines is fetched once.
  const [optionSlots, setOptionSlots] = useState<Map<string, PlateOptionSlot[]>>(
    new Map(),
  );

  const ensureOptionSlots = useCallback(
    async (product: Product) => {
      if (product.product_type !== "COMPOSITE") return;
      if (optionSlots.has(product.id)) return;
      // Non-fatal: a failed fetch just means no pills; the backend applies defaults.
      const slots = await recipeApi.listOptionSlots(product.id).catch(() => []);
      setOptionSlots((prev) => new Map(prev).set(product.id, slots));
    },
    [optionSlots],
  );

  // Who's editing — admins/managers bypass the per-item edit lock entirely.
  const { user } = usePermissions();
  const canOverride = canOverrideItemLock(user);

  // A ticking "now" so a line locks the instant it crosses the 5-minute window,
  // even while the waitress just sits in an open modal. 30s granularity is
  // plenty for a 5-minute rule.
  const [now, setNow] = useState<number>(() => Date.now());
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 30_000);
    return () => clearInterval(id);
  }, []);

  // A persisted line past its grace window is locked for non-managers. Session
  // items (no createdAt) are never locked. Uses a fresh clock at mutation time.
  const isLineLocked = (
    item: ProductWithQuantity,
    atMs: number = Date.now(),
  ): boolean => !canOverride && isItemPastGrace(item.createdAt, atMs);

  // Mobile layout: below 768px we render the Menú / Pedido tabs (Option B); the
  // desktop two-pane POS renders unchanged above it. `mobileView` toggles the tabs.
  const [isMobile, setIsMobile] = useState(false);
  const [mobileView, setMobileView] = useState<"menu" | "order">("menu");
  useEffect(() => {
    const mq = window.matchMedia("(max-width: 767px)");
    const update = () => setIsMobile(mq.matches);
    update();
    mq.addEventListener("change", update);
    return () => mq.removeEventListener("change", update);
  }, []);

  // Fetch products on mount and pre-populate selected products from order
  useEffect(() => {
    const fetchProducts = async () => {
      setIsLoading(true);
      try {
        // Products that can be sold to customers directly: plain sellables,
        // composites (sold directly, decrement their ingredients' stock), and
        // BOTH (sellable + usable as an ingredient). INGREDIENT-only is excluded.
        const fetchedProducts = await productsApi.getAll([
          "SELLABLE",
          "COMPOSITE",
          "BOTH",
        ]);
        setProducts(fetchedProducts);

        // Pre-populate selected products from the order
        const initialSelectedProducts = new Map<string, ProductWithQuantity>();
        let counter = 0;
        openBill.products.forEach((orderProduct) => {
          const product = fetchedProducts.find(
            (p) => p.id === orderProduct.product.id,
          );
          if (product) {
            counter++;
            const lineItemId = `line-${counter}`;
            const adderName = orderProduct.created_by_name || "";
            const orderCreatorName = openBill.created_by?.name || "";
            initialSelectedProducts.set(lineItemId, {
              lineItemId,
              openBillProductId: orderProduct.open_bill_product_id,
              product,
              quantity: orderProduct.quantity,
              notes: orderProduct.notes || "",
              status: orderProduct.status,
              createdAt: orderProduct.created_at,
              createdByName:
                adderName && adderName !== orderCreatorName
                  ? adderName
                  : undefined,
              choices: (orderProduct.choices ?? []).map((c) => c.choice_id),
            });
          }
        });

        // Fetch option slots for each distinct composite product in the order so
        // saved lines can render their pills. The type comes from the catalog: the
        // product embedded in an order read carries no product_type.
        const compositeIds = Array.from(
          new Set(
            Array.from(initialSelectedProducts.values())
              .filter((line) => line.product.product_type === "COMPOSITE")
              .map((line) => line.product.id),
          ),
        );
        if (compositeIds.length > 0) {
          const slotResults = await Promise.all(
            compositeIds.map(async (pid) => {
              try {
                return [pid, await recipeApi.listOptionSlots(pid)] as const;
              } catch {
                return [pid, [] as PlateOptionSlot[]] as const;
              }
            }),
          );
          setOptionSlots((prev) => {
            const next = new Map(prev);
            for (const [pid, slots] of slotResults) next.set(pid, slots);
            return next;
          });
        }
        if (
          openBill.products.length > 0 &&
          !openBill.products.some((p) => p.created_at)
        ) {
          // The 5-minute item lock silently no-ops without per-item timestamps.
          console.warn(
            "[EditOrderForm] Open bill products have no `created_at`; the item edit lock cannot apply. Ensure GET /orders/:id returns created_at per product.",
          );
        }
        setSelectedProducts(initialSelectedProducts);
        setLineItemCounter(counter);
        setBaselineSignature(
          orderSignature(
            openBill.temporal_identifier,
            openBill.descriptor || "",
            Array.from(initialSelectedProducts.values()),
          ),
        );
      } catch (err) {
        console.error("Error fetching products:", err);
        setError("Failed to load products");
      } finally {
        setIsLoading(false);
      }
    };
    fetchProducts();
  }, [openBill.products]);

  // Unique categories for the filter pills
  const categories = useMemo(() => {
    return Array.from(
      new Set(products.map((p) => p.category).filter(Boolean)),
    ).sort();
  }, [products]);

  // Narrow by the active category pill first, then fuzzy-match the search query
  // (accent-insensitive, typo-tolerant) over product name and category.
  const filteredProducts = useMemo(() => {
    const byCategory =
      activeCategory !== "all"
        ? products.filter((product) => product.category === activeCategory)
        : products;
    return fuzzyFilter(byCategory, searchQuery, {
      keys: [
        { name: "name", weight: 2 },
        { name: "category", weight: 1 },
      ],
    });
  }, [products, searchQuery, activeCategory]);

  const handleProductSelect = (product: Product) => {
    // Composite plates may have option slots — fetch them once so the line can render pills.
    ensureOptionSlots(product);
    const weighed = isWeighedProduct(product);
    // Weighed products live on a single line — re-tapping focuses the existing
    // (still-editable) line instead of adding a duplicate. A locked old line is
    // skipped, so more of the same fish can be added on a fresh line.
    if (weighed) {
      const existing = Array.from(selectedProducts.values()).find(
        (p) => p.product.id === product.id && !isLineLocked(p),
      );
      if (existing) {
        setFocusLineItemId(existing.lineItemId);
        setFocusNonce((n) => n + 1);
        return;
      }
    }
    setLineItemCounter((prev) => {
      const lineItemId = `line-${prev + 1}`;
      const openBillProductId = crypto.randomUUID();
      setSelectedProducts((prevProducts) => {
        const newMap = new Map(prevProducts);
        newMap.set(lineItemId, {
          lineItemId,
          openBillProductId,
          product,
          // Weighed lines start with no weight (pending); the waitress types the
          // scale reading. Unit products start at 1.
          quantity: weighed ? 0 : 1,
          notes: "",
          choices: [],
        });
        return newMap;
      });
      if (weighed) {
        setFocusLineItemId(lineItemId);
        setFocusNonce((n) => n + 1);
      }
      return prev + 1;
    });
  };

  const handleQuantityChange = (lineItemId: string, newQuantity: number) => {
    const target = selectedProducts.get(lineItemId);
    if (target && isLineLocked(target)) return;
    const weighed = target ? isWeighedProduct(target.product) : false;
    // A unit line hitting 0 is removed; a weighed line stays as "pending" (no
    // weight yet) and is only removed via handleRemove.
    if (newQuantity <= 0 && !weighed) {
      setSelectedProducts((prev) => {
        const newMap = new Map(prev);
        newMap.delete(lineItemId);
        return newMap;
      });
    } else {
      setSelectedProducts((prev) => {
        const newMap = new Map(prev);
        const existing = newMap.get(lineItemId);
        if (existing) {
          newMap.set(lineItemId, {
            ...existing,
            quantity: Math.max(0, newQuantity),
          });
        }
        return newMap;
      });
    }
  };

  const handleRemove = (lineItemId: string) => {
    const target = selectedProducts.get(lineItemId);
    if (target && isLineLocked(target)) return;
    setSelectedProducts((prev) => {
      const newMap = new Map(prev);
      newMap.delete(lineItemId);
      return newMap;
    });
  };

  const handleNotesChange = (lineItemId: string, notes: string) => {
    const target = selectedProducts.get(lineItemId);
    if (target && isLineLocked(target)) return;
    setSelectedProducts((prev) => {
      const newMap = new Map(prev);
      const existing = newMap.get(lineItemId);
      if (existing) {
        newMap.set(lineItemId, {
          ...existing,
          notes,
        });
      }
      return newMap;
    });
  };

  const handleChoiceChange = (
    lineItemId: string,
    slotId: string,
    choiceId: string,
  ) => {
    const target = selectedProducts.get(lineItemId);
    if (target && isLineLocked(target)) return;
    setSelectedProducts((prev) => {
      const existing = prev.get(lineItemId);
      if (!existing) return prev;
      const slots = optionSlots.get(existing.product.id) ?? [];
      return new Map(prev).set(lineItemId, {
        ...existing,
        choices: selectChoice(slots, existing.choices, slotId, choiceId),
      });
    });
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();

    const pending = Array.from(selectedProducts.values()).filter(
      (p) => isWeighedProduct(p.product) && p.quantity <= 0,
    );
    if (pending.length > 0) {
      setError(
        `Ingresa el peso de: ${pending.map((p) => p.product.name).join(", ")}`,
      );
      return;
    }

    setIsSubmitting(true);
    setError(null);

    try {
      const orderProducts: OrderProductItem[] = Array.from(
        selectedProducts.values(),
      ).map(({ openBillProductId, product, quantity, notes, choices }) => {
        const item: OrderProductItem = {
          open_bill_product_id: openBillProductId,
          product_id: product.id,
          quantity,
          notes: notes.trim() || null,
        };
        // Resent on every update: a line without choices goes back to the slot defaults.
        const slots = optionSlots.get(product.id);
        if (slots && slots.length > 0) {
          item.choices = choicesPayload(slots, choices);
        }
        return item;
      });

      await updateOrder(openBill.id, {
        temporal_identifier: temporalIdentifier.trim(),
        descriptor: descriptor.trim() || null,
        products: orderProducts,
      });

      // Keep the modal open so the waitress doesn't lose their place hunting for
      // the order they just touched. Re-baseline to the just-saved state so the
      // button drops back to gray until they change something else.
      setBaselineSignature(
        orderSignature(
          temporalIdentifier,
          descriptor,
          Array.from(selectedProducts.values()),
        ),
      );
      onSuccess();
    } catch (err) {
      console.error("Error updating order:", err);
      setError(err instanceof Error ? err.message : "Failed to update order");
    } finally {
      setIsSubmitting(false);
    }
  };

  const selectedProductsArray = Array.from(selectedProducts.values());
  const orderCount = selectedProductsArray.length;
  // Live total from the current lines, so it grows as the waitress adds
  // products. `openBill.total_amount` is the stale server value from load and
  // must not be shown while editing.
  const linesTotal = selectedProductsArray.reduce(
    (sum, { product, quantity }) =>
      sum + parseFloat(product.total_price_with_taxes) * quantity,
    0,
  );
  // Recorded at creation and never changed by an edit.
  const deliveryFee =
    openBill.order_type === "delivery" && openBill.delivery_fee != null
      ? feeAmount(openBill.delivery_fee)
      : null;
  const orderTotal = linesTotal + (deliveryFee ?? 0);
  const deliveryFeeRow =
    deliveryFee === null ? null : (
      <div
        style={{
          display: "flex",
          justifyContent: "space-between",
          marginBottom: "0.35rem",
          fontSize: "0.85rem",
          color: "var(--color-text-secondary)",
          fontVariantNumeric: "tabular-nums",
        }}
      >
        <span>Productos {formatMoney(linesTotal)}</span>
        <span>{deliveryFeeLabel(deliveryFee, formatMoney)}</span>
      </div>
    );

  // Has the waitress changed anything since load / last save? Drives the update
  // button colour: gray when nothing's changed, green once there are edits.
  const currentSignature = useMemo(
    () =>
      orderSignature(
        temporalIdentifier,
        descriptor,
        Array.from(selectedProducts.values()),
      ),
    [temporalIdentifier, descriptor, selectedProducts],
  );
  const isDirty =
    baselineSignature !== null && currentSignature !== baselineSignature;

  const [pendingExit, setPendingExit] = useState<"close" | "pay" | null>(null);

  const leave = useCallback(
    (exit: "close" | "pay") => {
      onClose();
      if (exit === "pay") onPayClick?.();
    },
    [onClose, onPayClick],
  );

  const requestExit = useCallback(
    (exit: "close" | "pay") => {
      if (needsExitWarning(exit, isDirty)) setPendingExit(exit);
      else leave(exit);
    },
    [isDirty, leave],
  );

  // Esc to close + body scroll lock (mirrors the Modal primitive). Esc is a no-op
  // while inline-editing the identifier so it only cancels that edit, and while the
  // unsaved-changes warning is open, which handles it itself.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !isEditingTitle && !pendingExit) {
        requestExit("close");
      }
    };
    document.addEventListener("keydown", onKey);
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.removeEventListener("keydown", onKey);
      document.body.style.overflow = prevOverflow;
    };
  }, [requestExit, isEditingTitle, pendingExit]);

  const exitWarning = exitWarningCopy(
    pendingExit === "pay" ? "pay-edit" : "close-edit",
  );
  const unsavedChangesWarning = (
    <UnsavedChangesModal
      open={pendingExit !== null}
      message={exitWarning.message}
      confirmLabel={exitWarning.confirmLabel}
      onKeepEditing={() => setPendingExit(null)}
      onDiscard={() => {
        if (pendingExit) leave(pendingExit);
      }}
    />
  );

  // Gray (pristine) vs green (has edits). Inline styles override the Button's
  // primary variant background.
  const updateButtonStyle: React.CSSProperties = isDirty
    ? {
        backgroundColor: "var(--color-success)",
        borderColor: "var(--color-success)",
        color: "#fff",
      }
    : {
        backgroundColor: "var(--color-neutral-bg)",
        borderColor: "var(--color-border)",
        color: "var(--color-text-muted)",
      };
  const qtyInOrderFor = (productId: string) =>
    selectedProductsArray
      .filter((p) => p.product.id === productId)
      .reduce((sum, p) => sum + p.quantity, 0);
  const productInOrder = (productId: string) =>
    selectedProductsArray.some((p) => p.product.id === productId);

  // Weighed lines with no weight yet block submit — a fish left "pending" would
  // otherwise be charged as 0.
  const pendingWeightNames = selectedProductsArray
    .filter((p) => isWeighedProduct(p.product) && p.quantity <= 0)
    .map((p) => p.product.name);
  const hasPendingWeight = pendingWeightNames.length > 0;

  const pendingWeightHint = hasPendingWeight ? (
    <div
      style={{
        marginBottom: "0.5rem",
        fontSize: "0.8rem",
        fontWeight: 600,
        color: "var(--color-danger)",
        textAlign: "center",
      }}
    >
      Falta el peso de: {pendingWeightNames.join(", ")}
    </div>
  ) : null;

  const groupedProducts = useMemo(() => {
    const productMap = new Map<
      string,
      {
        product: (typeof openBill.products)[0]["product"];
        totalQuantity: number;
      }
    >();
    openBill.products.forEach(({ product, quantity }) => {
      if (productMap.has(product.id)) {
        productMap.get(product.id)!.totalQuantity += quantity;
      } else {
        productMap.set(product.id, { product, totalQuantity: quantity });
      }
    });
    return Array.from(productMap.values());
  }, [openBill.products]);

  const printTotals = useMemo(() => {
    let subtotal = 0;
    let totalVAT = 0;
    let totalICO = 0;
    openBill.products.forEach(({ product, quantity }) => {
      subtotal += parseFloat(product.unit_price) * quantity;
      totalVAT += parseFloat(product.vat_amount || "0") * quantity;
      totalICO += parseFloat(product.ico_amount || "0") * quantity;
    });
    return { subtotal, totalVAT, totalICO, total: subtotal + totalVAT + totalICO };
  }, [openBill.products]);

  // Browser fallback: opens a print window with the rendered HTML. Used when the
  // edge printer endpoint is unavailable (e.g. cloud mode, or printer offline).
  const browserPrint = () => {
    const printContentEl = printRef.current;
    if (!printContentEl) return;
    const printWindow = window.open("", "_blank");
    if (!printWindow) return;
    printWindow.document.write(
      generateInvoicePrintHTML({
        title: `Factura - ${openBill.temporal_identifier}`,
        content: printContentEl.innerHTML,
      }),
    );
    printWindow.document.close();
    printWindow.focus();
    setTimeout(() => {
      printWindow.print();
      printWindow.close();
    }, 250);
  };

  // Print on the edge node's physical receipt printer via POST /api/device/print.
  // Falls back to browser printing if the endpoint is unavailable or the printer
  // cannot be reached.
  const handlePrint = async () => {
    if (isPrinting) return;
    setIsPrinting(true);
    try {
      await printTicket({ open_bill_id: openBill.id });
    } catch (err) {
      console.error("Edge print failed, falling back to browser print:", err);
      browserPrint();
    } finally {
      setIsPrinting(false);
    }
  };

  const createdChip = formatDateTime(openBill.created_at, {
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
  });

  // Inline-editable identifier (shared by both layouts)
  const identifierBlock = (
    <div
      style={{
        display: "flex",
        alignItems: "center",
        gap: "0.5rem",
      }}
    >
      {isEditingTitle ? (
        <input
          autoFocus
          type="text"
          value={temporalIdentifier}
          onChange={(e) => setTemporalIdentifier(e.target.value)}
          onBlur={() => {
            if (!temporalIdentifier.trim()) {
              setTemporalIdentifier(openBill.temporal_identifier);
            }
            setIsEditingTitle(false);
          }}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              if (!temporalIdentifier.trim()) {
                setTemporalIdentifier(openBill.temporal_identifier);
              }
              setIsEditingTitle(false);
            }
            if (e.key === "Escape") {
              setTemporalIdentifier(openBill.temporal_identifier);
              setIsEditingTitle(false);
            }
          }}
          style={{
            backgroundColor: "var(--color-bg)",
            color: "var(--color-primary)",
            padding: "0.25rem 0.5rem",
            borderRadius: "var(--radius-sm)",
            fontWeight: 800,
            fontSize: "1.15rem",
            border: "1px solid var(--color-primary)",
            outline: "none",
            fontFamily: "inherit",
            width: "auto",
            minWidth: "120px",
          }}
        />
      ) : (
        <h2
          style={{
            margin: 0,
            fontSize: "1.25rem",
            fontWeight: 800,
            letterSpacing: "-0.01em",
            color: "var(--color-text-primary)",
            whiteSpace: "nowrap",
            overflow: "hidden",
            textOverflow: "ellipsis",
          }}
        >
          {temporalIdentifier}
        </h2>
      )}
      <button
        type="button"
        onClick={() => setIsEditingTitle(true)}
        title="Editar identificador"
        style={{
          background: "none",
          border: "none",
          cursor: "pointer",
          padding: "0.2rem",
          display: "flex",
          alignItems: "center",
          color: "var(--color-text-muted)",
          borderRadius: "var(--radius-sm)",
        }}
      >
        <svg
          width="15"
          height="15"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
        >
          <path d="M17 3a2.85 2.83 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5Z" />
          <path d="m15 5 4 4" />
        </svg>
      </button>
    </div>
  );

  // Hidden print content (shared by both layouts) — referenced by handlePrint via printRef
  const printContent = (
    <div style={{ display: "none" }}>
      <div ref={printRef}>
        <div className="header">
          <div className="bill-number">
            Factura - {openBill.temporal_identifier}
          </div>
          <div className="date">{formatDateTime(openBill.created_at)}</div>
          {openBill.created_by && (
            <div className="date">
              Atendido por: {openBill.created_by.name}
            </div>
          )}
        </div>
        <div className="items">
          {groupedProducts.map(({ product, totalQuantity }) => {
            const itemTotal =
              parseFloat(product.total_price_with_taxes) * totalQuantity;
            return (
              <div key={product.id} className="item">
                <div className="item-name">{product.name}</div>
                <div className="item-details">
                  <span>
                    ${product.total_price_with_taxes} x {totalQuantity}
                  </span>
                  <span>${itemTotal.toFixed(2)}</span>
                </div>
              </div>
            );
          })}
        </div>
        <div className="totals">
          <div className="total-row">
            <span>Subtotal:</span>
            <span>${printTotals.subtotal.toFixed(2)}</span>
          </div>
          <div className="total-row">
            <span>IVA:</span>
            <span>${printTotals.totalVAT.toFixed(2)}</span>
          </div>
          <div className="total-row">
            <span>ICO:</span>
            <span>${printTotals.totalICO.toFixed(2)}</span>
          </div>
          <div className="total-row final">
            <span>TOTAL:</span>
            <span>${printTotals.total.toFixed(2)}</span>
          </div>
        </div>
        <ReceiptFooter />
      </div>
    </div>
  );

  // ───────────────────────────── Mobile (Option B) ─────────────────────────────
  if (isMobile) {
    return (
      <>
        <div
          inert={pendingExit !== null}
          style={{
            position: "fixed",
            inset: 0,
            backgroundColor: "var(--color-overlay)",
            display: "flex",
            zIndex: 1000,
          }}
          onClick={() => requestExit("close")}
        >
          <div
            role="dialog"
            aria-modal="true"
            onClick={(e) => e.stopPropagation()}
            style={{
              backgroundColor: "var(--color-surface)",
              width: "100%",
              height: "100%",
              display: "flex",
              flexDirection: "column",
              overflow: "hidden",
            }}
          >
            {printContent}

            {/* Header */}
            <header
              style={{
                flex: "none",
                display: "flex",
                alignItems: "center",
                gap: "0.75rem",
                padding: "0.75rem 0.875rem",
                borderBottom: "1px solid var(--color-border)",
              }}
            >
              <button
                type="button"
                onClick={() => requestExit("close")}
                title="Volver"
                style={{
                  width: "38px",
                  height: "38px",
                  flex: "none",
                  borderRadius: "var(--radius-md)",
                  border: "1px solid var(--color-border)",
                  backgroundColor: "var(--color-surface)",
                  color: "var(--color-text-secondary)",
                  cursor: "pointer",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                }}
              >
                <svg
                  width="19"
                  height="19"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="2.4"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                >
                  <polyline points="15 18 9 12 15 6" />
                </svg>
              </button>
              <div style={{ minWidth: 0, flex: 1 }}>
                {identifierBlock}
                {openBill.created_by?.name && (
                  <div
                    style={{
                      fontSize: "0.78rem",
                      color: "var(--color-text-secondary)",
                      marginTop: "0.1rem",
                    }}
                  >
                    Mesero: {openBill.created_by.name} · {createdChip}
                  </div>
                )}
              </div>
            </header>

            {/* Segmented control */}
            <div
              style={{
                flex: "none",
                display: "flex",
                gap: "4px",
                margin: "0.6rem 0.875rem",
                padding: "4px",
                backgroundColor: "var(--color-bg)",
                borderRadius: "var(--radius-md)",
              }}
            >
              {(["menu", "order"] as const).map((v) => {
                const on = mobileView === v;
                return (
                  <button
                    key={v}
                    type="button"
                    onClick={() => setMobileView(v)}
                    style={{
                      flex: 1,
                      border: "none",
                      cursor: "pointer",
                      fontFamily: "inherit",
                      fontSize: "0.9rem",
                      fontWeight: 700,
                      padding: "0.55rem",
                      borderRadius: "var(--radius-sm)",
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                      gap: "0.4rem",
                      backgroundColor: on ? "var(--color-surface)" : "transparent",
                      color: on
                        ? "var(--color-text-primary)"
                        : "var(--color-text-secondary)",
                      boxShadow: on ? "var(--shadow-sm)" : "none",
                    }}
                  >
                    {v === "menu" ? "Menú" : "Pedido"}
                    {v === "order" && orderCount > 0 && (
                      <span
                        style={{
                          backgroundColor: "var(--color-primary)",
                          color: "white",
                          fontSize: "0.7rem",
                          fontWeight: 800,
                          minWidth: "18px",
                          height: "18px",
                          padding: "0 5px",
                          borderRadius: "999px",
                          display: "flex",
                          alignItems: "center",
                          justifyContent: "center",
                        }}
                      >
                        {orderCount}
                      </span>
                    )}
                  </button>
                );
              })}
            </div>

            {error && (
              <div
                style={{
                  flex: "none",
                  margin: "0 0.875rem 0.5rem",
                  padding: "0.625rem 0.875rem",
                  backgroundColor: "var(--color-danger-light)",
                  border: "1px solid var(--color-danger)",
                  borderRadius: "var(--radius-md)",
                  color: "var(--color-danger)",
                  fontWeight: 500,
                  fontSize: "0.85rem",
                }}
              >
                {error}
              </div>
            )}

            <form
              onSubmit={handleSubmit}
              style={{
                flex: 1,
                display: "flex",
                flexDirection: "column",
                minHeight: 0,
              }}
            >
              {mobileView === "menu" ? (
                <>
                  {/* Search */}
                  <div style={{ flex: "none", padding: "0 0.875rem 0.6rem" }}>
                    <Input
                      type="search"
                      placeholder="Buscar producto..."
                      value={searchQuery}
                      onChange={(e) => setSearchQuery(e.target.value)}
                    />
                  </div>
                  {/* Category pills */}
                  {categories.length > 0 && (
                    <div style={{ flex: "none", padding: "0 0.875rem 0.6rem" }}>
                      <CategoryPills
                        categories={categories}
                        active={activeCategory}
                        onChange={setActiveCategory}
                        compact
                      />
                    </div>
                  )}
                  {/* Product grid (2-col) */}
                  <div
                    style={{
                      flex: 1,
                      overflowY: "auto",
                      minHeight: 0,
                      padding: "0 0.875rem 0.875rem",
                      display: "grid",
                      gridTemplateColumns: "1fr 1fr",
                      gridAutoRows: "min-content",
                      gap: "0.6rem",
                    }}
                  >
                    {isLoading ? (
                      <div
                        style={{
                          gridColumn: "1 / -1",
                          padding: "2.5rem",
                          textAlign: "center",
                          color: "var(--color-text-secondary)",
                        }}
                      >
                        Cargando productos...
                      </div>
                    ) : filteredProducts.length === 0 ? (
                      <div
                        style={{
                          gridColumn: "1 / -1",
                          padding: "2.5rem",
                          textAlign: "center",
                          color: "var(--color-text-secondary)",
                        }}
                      >
                        No se encontraron productos
                      </div>
                    ) : (
                      filteredProducts.map((product) => (
                        <ProductCard
                          key={product.id}
                          product={product}
                          qtyInOrder={qtyInOrderFor(product.id)}
                          inOrder={productInOrder(product.id)}
                          onAdd={handleProductSelect}
                        />
                      ))
                    )}
                  </div>
                </>
              ) : (
                <>
                  {/* Descriptor */}
                  <div style={{ flex: "none", padding: "0 0.875rem 0.6rem" }}>
                    <Textarea
                      value={descriptor}
                      onChange={(e) => setDescriptor(e.target.value)}
                      placeholder="Descriptor (opcional): cliente, mesa..."
                      rows={2}
                    />
                  </div>
                  {/* Items */}
                  <div
                    style={{
                      flex: 1,
                      overflowY: "auto",
                      minHeight: 0,
                      padding: "0 0.875rem",
                    }}
                  >
                    {orderCount === 0 ? (
                      <div
                        style={{
                          padding: "2.5rem 1rem",
                          textAlign: "center",
                          color: "var(--color-text-muted)",
                          fontSize: "0.9rem",
                        }}
                      >
                        Toca <strong>Menú</strong> para agregar productos.
                      </div>
                    ) : (
                      selectedProductsArray.map((item) => (
                        <OrderLineItem
                          key={item.lineItemId}
                          item={{
                            ...item,
                            optionSlots: optionSlots.get(item.product.id),
                          }}
                          locked={isLineLocked(item, now)}
                          onQuantityChange={handleQuantityChange}
                          onNotesChange={handleNotesChange}
                          onRemove={handleRemove}
                          onChoiceChange={handleChoiceChange}
                          focusSignal={
                            focusLineItemId === item.lineItemId ? focusNonce : 0
                          }
                        />
                      ))
                    )}
                  </div>
                  {/* Quick actions */}
                  <div
                    style={{
                      flex: "none",
                      display: "flex",
                      gap: "0.5rem",
                      flexWrap: "wrap",
                      padding: "0.6rem 0.875rem",
                      borderTop: "1px solid var(--color-border)",
                    }}
                  >
                    <Button
                      type="button"
                      variant="secondary"
                      size="sm"
                      onClick={handlePrint}
                      disabled={isPrinting}
                    >
                      {isPrinting ? "Imprimiendo..." : "Imprimir"}
                    </Button>
                    {onPayClick && (
                      <PermissionGate permission={PERMISSIONS.ORDERS_PAY}>
                        <Button
                          type="button"
                          size="sm"
                          onClick={() => requestExit("pay")}
                        >
                          Pagar Cuenta
                        </Button>
                      </PermissionGate>
                    )}
                    {onRemoveClick && (
                      <PermissionGate permission={PERMISSIONS.ORDERS_DELETE}>
                        <Button
                          type="button"
                          variant="danger"
                          size="sm"
                          onClick={() => {
                            onClose();
                            onRemoveClick();
                          }}
                        >
                          Eliminar
                        </Button>
                      </PermissionGate>
                    )}
                  </div>
                </>
              )}

              {/* Footer: total + submit */}
              <div
                style={{
                  flex: "none",
                  borderTop: "1px solid var(--color-border)",
                  padding: "0.75rem 0.875rem 0.9rem",
                  backgroundColor: "var(--color-bg)",
                }}
              >
                {deliveryFeeRow}
                <div
                  style={{
                    display: "flex",
                    justifyContent: "space-between",
                    alignItems: "baseline",
                    marginBottom: "0.6rem",
                  }}
                >
                  <span
                    style={{
                      fontSize: "0.95rem",
                      fontWeight: 700,
                      color: "var(--color-text-primary)",
                    }}
                  >
                    Total
                  </span>
                  <span
                    style={{
                      fontSize: "1.35rem",
                      fontWeight: 800,
                      color: "var(--color-primary)",
                      fontVariantNumeric: "tabular-nums",
                    }}
                  >
                    {formatMoney(orderTotal)}
                  </span>
                </div>
                {pendingWeightHint}
                <Button
                  type="submit"
                  fullWidth
                  size="lg"
                  disabled={isSubmitting || hasPendingWeight}
                  leftIcon={sendIcon}
                  style={updateButtonStyle}
                >
                  {isSubmitting ? "Actualizando..." : "Actualizar Orden"}
                </Button>
              </div>
            </form>
          </div>
        </div>
        {unsavedChangesWarning}
      </>
    );
  }

  // ───────────────────────────── Desktop (two-pane POS) ─────────────────────────
  return (
    <>
      <div
        inert={pendingExit !== null}
        style={{
          position: "fixed",
          inset: 0,
          backgroundColor: "var(--color-overlay)",
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          zIndex: 1000,
          padding: "1rem",
        }}
        onClick={() => requestExit("close")}
      >
        <div
          role="dialog"
          aria-modal="true"
          style={{
            backgroundColor: "var(--color-surface)",
            borderRadius: "var(--radius-lg)",
            width: "min(1280px, 96vw)",
            height: "92vh",
            maxHeight: "92vh",
            display: "flex",
            flexDirection: "column",
            overflow: "hidden",
            boxShadow: "var(--shadow-xl)",
            border: "1px solid var(--color-border)",
          }}
          onClick={(e) => e.stopPropagation()}
        >
          {/* Header */}
          <header
            style={{
              flex: "none",
              display: "flex",
              alignItems: "center",
              gap: "0.875rem",
              padding: "0.875rem 1.25rem",
              borderBottom: "1px solid var(--color-border)",
              backgroundColor: "var(--color-surface)",
            }}
          >
            <button
              type="button"
              onClick={() => requestExit("close")}
              title="Volver"
              style={{
                width: "42px",
                height: "42px",
                flex: "none",
                borderRadius: "var(--radius-md)",
                border: "1px solid var(--color-border)",
                backgroundColor: "var(--color-surface)",
                color: "var(--color-text-secondary)",
                cursor: "pointer",
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
              }}
            >
              <svg
                width="20"
                height="20"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="2.4"
                strokeLinecap="round"
                strokeLinejoin="round"
              >
                <polyline points="15 18 9 12 15 6" />
              </svg>
            </button>

            {/* Editable identifier + meta */}
            <div style={{ minWidth: 0 }}>
              {identifierBlock}
              {openBill.created_by?.name && (
                <div
                  style={{
                    fontSize: "0.8rem",
                    color: "var(--color-text-secondary)",
                    marginTop: "0.15rem",
                  }}
                >
                  Mesero: {openBill.created_by.name} · {createdChip}
                </div>
              )}
            </div>

            {/* Actions */}
            <div
              style={{
                marginLeft: "auto",
                display: "flex",
                alignItems: "center",
                gap: "0.5rem",
                flexWrap: "wrap",
              }}
            >
              <Button
                type="button"
                variant="secondary"
                size="sm"
                onClick={handlePrint}
                disabled={isPrinting}
                leftIcon={
                  <svg
                    width="15"
                    height="15"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="2"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  >
                    <polyline points="6 9 6 2 18 2 18 9" />
                    <path d="M6 18H4a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2h-2" />
                    <rect x="6" y="14" width="12" height="8" />
                  </svg>
                }
              >
                {isPrinting ? "Imprimiendo..." : "Imprimir"}
              </Button>
              {onPayClick && (
                <PermissionGate permission={PERMISSIONS.ORDERS_PAY}>
                  <Button
                    type="button"
                    size="sm"
                    onClick={() => requestExit("pay")}
                    leftIcon={
                      <svg
                        width="15"
                        height="15"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth="2"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                      >
                        <line x1="12" y1="1" x2="12" y2="23" />
                        <path d="M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6" />
                      </svg>
                    }
                  >
                    Pagar Cuenta
                  </Button>
                </PermissionGate>
              )}
              {onRemoveClick && (
                <PermissionGate permission={PERMISSIONS.ORDERS_DELETE}>
                  <Button
                    type="button"
                    variant="danger"
                    size="sm"
                    onClick={() => {
                      onClose();
                      onRemoveClick();
                    }}
                    leftIcon={
                      <svg
                        width="15"
                        height="15"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth="2"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                      >
                        <polyline points="3 6 5 6 21 6" />
                        <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />
                      </svg>
                    }
                  >
                    Eliminar
                  </Button>
                </PermissionGate>
              )}
            </div>
          </header>

          {printContent}

          {error && (
            <div
              style={{
                flex: "none",
                padding: "0.75rem 1.25rem",
                backgroundColor: "var(--color-danger-light)",
                borderBottom: "1px solid var(--color-danger)",
                color: "var(--color-danger)",
                fontWeight: 500,
              }}
            >
              {error}
            </div>
          )}

          {/* Two-pane body */}
          <form
            onSubmit={handleSubmit}
            style={{ flex: 1, display: "flex", minHeight: 0 }}
          >
            {/* Left: menu */}
            <section
              style={{
                flex: 1,
                minWidth: 0,
                display: "flex",
                flexDirection: "column",
                padding: "1.125rem 1.25rem",
              }}
            >
              {/* Search + category pills */}
              <div style={{ flex: "none", marginBottom: "1rem" }}>
                <Input
                  type="search"
                  placeholder="Buscar productos..."
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                />
                <div style={{ marginTop: "0.875rem" }}>
                  <CategoryPills
                    categories={categories}
                    active={activeCategory}
                    onChange={setActiveCategory}
                    compact={false}
                  />
                </div>
              </div>

              {/* Product grid */}
              <div
                style={{
                  flex: 1,
                  overflowY: "auto",
                  display: "grid",
                  gridTemplateColumns: "repeat(auto-fill, minmax(180px, 1fr))",
                  gridAutoRows: "min-content",
                  gap: "1rem",
                  paddingBottom: "0.25rem",
                }}
              >
                {isLoading ? (
                  <div
                    style={{
                      gridColumn: "1 / -1",
                      padding: "3rem",
                      textAlign: "center",
                      color: "var(--color-text-secondary)",
                    }}
                  >
                    Cargando productos...
                  </div>
                ) : filteredProducts.length === 0 ? (
                  <div
                    style={{
                      gridColumn: "1 / -1",
                      padding: "3rem",
                      textAlign: "center",
                      color: "var(--color-text-secondary)",
                    }}
                  >
                    No se encontraron productos
                  </div>
                ) : (
                  filteredProducts.map((product) => (
                    <ProductCard
                      key={product.id}
                      product={product}
                      qtyInOrder={qtyInOrderFor(product.id)}
                      inOrder={productInOrder(product.id)}
                      onAdd={handleProductSelect}
                      showPhoto
                    />
                  ))
                )}
              </div>
            </section>

            {/* Right: order sidebar */}
            <aside
              style={{
                width: "360px",
                flex: "none",
                display: "flex",
                flexDirection: "column",
                borderLeft: "1px solid var(--color-border)",
                backgroundColor: "var(--color-surface)",
                minHeight: 0,
              }}
            >
              {/* Sidebar header */}
              <div
                style={{
                  flex: "none",
                  padding: "1.125rem 1.25rem 0.875rem",
                  borderBottom: "1px solid var(--color-border)",
                }}
              >
                <div
                  style={{
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "space-between",
                    marginBottom: "0.75rem",
                  }}
                >
                  <h3
                    style={{
                      margin: 0,
                      fontSize: "1.05rem",
                      fontWeight: 700,
                      color: "var(--color-text-primary)",
                    }}
                  >
                    Pedido actual
                  </h3>
                  <span
                    style={{
                      fontSize: "0.8rem",
                      color: "var(--color-text-secondary)",
                    }}
                  >
                    {orderCount} {orderCount === 1 ? "producto" : "productos"}
                  </span>
                </div>
                <Textarea
                  value={descriptor}
                  onChange={(e) => setDescriptor(e.target.value)}
                  placeholder="Descriptor (opcional): cliente, mesa..."
                  rows={2}
                />
              </div>

              {/* Items */}
              <div
                style={{
                  flex: 1,
                  overflowY: "auto",
                  padding: "0.5rem 1rem",
                  minHeight: 0,
                }}
              >
                {orderCount === 0 ? (
                  <div
                    style={{
                      padding: "2.5rem 1rem",
                      textAlign: "center",
                      color: "var(--color-text-muted)",
                      fontSize: "0.9rem",
                    }}
                  >
                    Toca un producto para agregarlo al pedido.
                  </div>
                ) : (
                  selectedProductsArray.map((item) => (
                    <OrderLineItem
                      key={item.lineItemId}
                      item={{
                        ...item,
                        optionSlots: optionSlots.get(item.product.id),
                      }}
                      locked={isLineLocked(item, now)}
                      onQuantityChange={handleQuantityChange}
                      onNotesChange={handleNotesChange}
                      onRemove={handleRemove}
                      onChoiceChange={handleChoiceChange}
                      focusSignal={
                        focusLineItemId === item.lineItemId ? focusNonce : 0
                      }
                    />
                  ))
                )}
              </div>

              {/* Footer: total + submit */}
              <div
                style={{
                  flex: "none",
                  borderTop: "1px solid var(--color-border)",
                  padding: "1rem 1.25rem 1.125rem",
                  backgroundColor: "var(--color-bg)",
                }}
              >
                {deliveryFeeRow}
                <div
                  style={{
                    display: "flex",
                    justifyContent: "space-between",
                    alignItems: "baseline",
                    marginBottom: "0.875rem",
                  }}
                >
                  <span
                    style={{
                      fontSize: "1rem",
                      fontWeight: 700,
                      color: "var(--color-text-primary)",
                    }}
                  >
                    Total
                  </span>
                  <span
                    style={{
                      fontSize: "1.4rem",
                      fontWeight: 800,
                      color: "var(--color-primary)",
                      fontVariantNumeric: "tabular-nums",
                    }}
                  >
                    {formatMoney(orderTotal)}
                  </span>
                </div>
                {pendingWeightHint}
                <Button
                  type="submit"
                  fullWidth
                  size="lg"
                  disabled={isSubmitting || hasPendingWeight}
                  leftIcon={sendIcon}
                  style={updateButtonStyle}
                >
                  {isSubmitting ? "Actualizando..." : "Actualizar Orden"}
                </Button>
              </div>
            </aside>
          </form>
        </div>
      </div>
      {unsavedChangesWarning}
    </>
  );
}
