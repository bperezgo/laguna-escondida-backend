"use client";

import { useMemo, useState } from "react";
import { productsApi } from "@/lib/api/products";
import type {
  Product,
  CreateProductRequest,
  UpdateProductRequest,
} from "@/types/product";
import ProductList from "@/components/products/ProductList";
import ProductForm from "@/components/products/ProductForm";
import { takenSkus } from "@/lib/products/sku";
import { showAgentAvailability } from "@/lib/products/agentAvailability";
import { applyPhotoChange, type PhotoChange } from "@/lib/products/photo";
import Link from "next/link";
import { PermissionGate } from "@/components/permissions";
import { PERMISSIONS, usePermissions } from "@/lib/permissions";
import { showGridLink } from "@/lib/catalogGrid/access";

interface ProductsPageClientProps {
  initialProducts: Product[];
}

export default function ProductsPageClient({
  initialProducts,
}: ProductsPageClientProps) {
  const { isLoading: permissionsLoading, isEdge, hasPermission, organization } = usePermissions();
  const gridLink = showGridLink({
    isLoading: permissionsLoading,
    isEdge,
    canImport: hasPermission(PERMISSIONS.CATALOG_IMPORT),
  });
  const [products, setProducts] = useState<Product[]>(initialProducts);
  const [loading, setLoading] = useState<boolean>(false);
  const [error, setError] = useState<string>("");
  const [showForm, setShowForm] = useState<boolean>(false);
  const [editingProduct, setEditingProduct] = useState<Product | null>(null);
  const [formLoading, setFormLoading] = useState<boolean>(false);
  const [photoSubmitError, setPhotoSubmitError] = useState<string>("");
  const organizationSkus = useMemo(
    () => takenSkus(products.map((p) => p.sku)),
    [products]
  );

  const loadProducts = async () => {
    try {
      setLoading(true);
      setError("");
      const fetchedProducts = await productsApi.getAll();
      setProducts(fetchedProducts);
    } catch (err) {
      const errorMessage =
        err instanceof Error ? err.message : "Failed to load products";
      setError(errorMessage);
      console.error("Error loading products:", err);
    } finally {
      setLoading(false);
    }
  };

  const handleCreate = () => {
    setEditingProduct(null);
    setShowForm(true);
  };

  const handleEdit = (product: Product) => {
    setEditingProduct(product);
    setShowForm(true);
  };

  const handleFormSubmit = async (
    data: CreateProductRequest | UpdateProductRequest,
    photo: PhotoChange
  ) => {
    try {
      setFormLoading(true);
      setError("");
      setPhotoSubmitError("");

      const saved = editingProduct
        ? await productsApi.update(editingProduct.id, data as UpdateProductRequest)
        : await productsApi.create(data as CreateProductRequest);

      const photoResult = await applyPhotoChange(saved, photo, productsApi);
      await loadProducts();
      if (!photoResult.ok) {
        setEditingProduct(photoResult.product);
        setPhotoSubmitError(photoResult.error);
        return;
      }
      setShowForm(false);
      setEditingProduct(null);
    } catch (err) {
      const errorMessage =
        err instanceof Error ? err.message : "Failed to save product";
      setError(errorMessage);
      console.error("Error saving product:", err);
    } finally {
      setFormLoading(false);
    }
  };

  const handleDelete = async (id: string) => {
    if (!confirm("¿Estás seguro de que quieres eliminar este producto?")) {
      return;
    }

    try {
      setError("");
      await productsApi.delete(id);
      // Reload products list
      await loadProducts();
    } catch (err) {
      const errorMessage =
        err instanceof Error ? err.message : "Failed to delete product";
      setError(errorMessage);
      console.error("Error deleting product:", err);
    }
  };

  const handleCancel = () => {
    setShowForm(false);
    setEditingProduct(null);
    setError("");
    setPhotoSubmitError("");
  };

  return (
    <div
      style={{
        minHeight: "100vh",
        backgroundColor: "var(--color-bg)",
        padding: "2rem",
      }}
    >
      <div
        style={{
          maxWidth: "1200px",
          margin: "0 auto",
        }}
      >
        {/* Header */}
        <div
          style={{
            display: "flex",
            justifyContent: "space-between",
            alignItems: "center",
            marginBottom: "2rem",
            flexWrap: "wrap",
            gap: "1rem",
          }}
        >
          <div>
            <h1
              style={{
                margin: 0,
                fontSize: "2rem",
                fontWeight: "bold",
                color: "var(--color-text-primary)",
              }}
            >
              Productos
            </h1>
            <p
              style={{
                margin: "0.5rem 0 0 0",
                color: "var(--color-text-secondary)",
                fontSize: "1rem",
              }}
            >
              Administra los productos de tu restaurante
            </p>
          </div>
          <div style={{ display: "flex", gap: "0.75rem", alignItems: "center", flexWrap: "wrap" }}>
          {gridLink && (
            <Link
              href="/products/importar"
              style={{
                padding: "0.75rem 1.25rem",
                border: "1px solid var(--color-primary)",
                borderRadius: "var(--radius-sm)",
                color: "var(--color-primary)",
                fontWeight: 500,
                textDecoration: "none",
              }}
            >
              Catálogo inicial
            </Link>
          )}
          <PermissionGate permission={PERMISSIONS.PRODUCTS_CREATE}>
            <button
              onClick={handleCreate}
              style={{
                padding: "0.75rem 1.5rem",
                backgroundColor: "var(--color-success)",
                color: "white",
                border: "none",
                borderRadius: "var(--radius-sm)",
                cursor: "pointer",
                fontSize: "1rem",
                fontWeight: "500",
                boxShadow: "var(--shadow-sm)",
                transition: "background-color var(--transition-normal)",
              }}
              onMouseEnter={(e) => {
                e.currentTarget.style.backgroundColor = "var(--color-success-hover)";
              }}
              onMouseLeave={(e) => {
                e.currentTarget.style.backgroundColor = "var(--color-success)";
              }}
            >
              + Crear Producto
            </button>
          </PermissionGate>
          </div>
        </div>

        {/* Error Message */}
        {error && (
          <div
            style={{
              padding: "1rem",
              backgroundColor: "var(--color-danger-light)",
              color: "var(--color-danger)",
              border: "1px solid var(--color-danger)",
              borderRadius: "var(--radius-sm)",
              marginBottom: "1.5rem",
            }}
          >
            <strong>Error:</strong> {error}
          </div>
        )}

        {/* Products List */}
        <ProductList
          products={products}
          onEdit={handleEdit}
          onDelete={handleDelete}
          isLoading={loading}
        />

        {/* Product Form Modal */}
        {showForm && (
          <ProductForm
            product={editingProduct}
            onSubmit={handleFormSubmit}
            onCancel={handleCancel}
            isLoading={formLoading}
            takenSkus={organizationSkus}
            showAgentAvailability={showAgentAvailability(isEdge, organization?.plan)}
            showPhoto={!isEdge}
            photoSubmitError={photoSubmitError}
          />
        )}
      </div>
    </div>
  );
}
