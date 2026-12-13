"use client";

import { useState, useEffect, useMemo, useRef } from "react";
import type {
  Product,
  CreateProductRequest,
  UpdateProductRequest,
  ProductType,
  UnitOfMeasure,
} from "@/types/product";
import { PRODUCT_TYPES, UNITS_OF_MEASURE, PREPARATION_AREAS, PRIORITY_LEVELS, requiresPricing } from "@/types/product";
import { productsApi } from "@/lib/api/products";
import { fractionToPercentage } from "@/lib/taxes/percent";
import { initialSkuField, skuFieldValue, typeSku } from "@/lib/products/sku";
import { initialAgentAvailability, withAgentAvailability } from "@/lib/products/agentAvailability";
import { photoSrc, validatePhotoFile, type PhotoChange } from "@/lib/products/photo";
import { Modal, Input, Select, Textarea, Button } from "@/components/ui";
import IngredientsEditor from "@/components/products/IngredientsEditor";
import OptionSlotsEditor from "@/components/products/OptionSlotsEditor";

interface ProductFormProps {
  product?: Product | null;
  onSubmit: (
    data: CreateProductRequest | UpdateProductRequest,
    photo: PhotoChange
  ) => Promise<void>;
  onCancel: () => void;
  isLoading?: boolean;
  takenSkus?: ReadonlySet<string>;
  showAgentAvailability?: boolean;
  // The photo controls are cloud-only: the box only downloads thumbnails.
  showPhoto?: boolean;
  // A photo refused after the product itself saved, shown under the photo controls.
  photoSubmitError?: string;
}

const NO_TAKEN_SKUS: ReadonlySet<string> = new Set();

export default function ProductForm({
  product,
  onSubmit,
  onCancel,
  isLoading = false,
  takenSkus = NO_TAKEN_SKUS,
  showAgentAvailability = false,
  showPhoto = false,
  photoSubmitError = "",
}: ProductFormProps) {
  const [formData, setFormData] = useState({
    name: product?.name || "",
    category: product?.category || "",
    product_type: (product?.product_type || "SELLABLE") as ProductType,
    unit_of_measure: (product?.unit_of_measure || "unit") as UnitOfMeasure,
    vat: product ? fractionToPercentage(product.vat) : "",
    ico: product ? fractionToPercentage(product.ico) : "",
    description: product?.description || "",
    total_price_with_taxes: product?.total_price_with_taxes?.toString() || "",
  });

  const [skuField, setSkuField] = useState(() =>
    initialSkuField(product ? product.sku || "" : undefined)
  );

  const [errors, setErrors] = useState<Record<string, string>>({});
  const [categories, setCategories] = useState<string[]>([]);
  const [showCategorySuggestions, setShowCategorySuggestions] = useState(false);
  const categoryInputRef = useRef<HTMLInputElement>(null);
  const suggestionsRef = useRef<HTMLDivElement>(null);

  // Product Responsibility State — initialized from the product's embedded responsibility
  const [hasResponsibility, setHasResponsibility] = useState(
    !!product?.preparation_responsibility
  );
  const [responsibilityArea, setResponsibilityArea] = useState(
    product?.preparation_responsibility?.area || ""
  );
  const [responsibilityPriority, setResponsibilityPriority] = useState(
    product?.preparation_responsibility?.priority?.toString() || "0"
  );
  const [availableToAgent, setAvailableToAgent] = useState(() => initialAgentAvailability(product));
  const [photoChange, setPhotoChange] = useState<PhotoChange>({ kind: "keep" });
  const [photoError, setPhotoError] = useState("");
  const photoInputRef = useRef<HTMLInputElement>(null);
  const currentPhoto = product ? photoSrc(product) : null;

  const chosenPreview = useMemo(
    () => (photoChange.kind === "replace" ? URL.createObjectURL(photoChange.file) : null),
    [photoChange]
  );
  useEffect(() => () => {
    if (chosenPreview) URL.revokeObjectURL(chosenPreview);
  }, [chosenPreview]);

  const shownPhoto = photoChange.kind === "replace" ? chosenPreview : photoChange.kind === "remove" ? null : currentPhoto;

  const handlePhotoChosen = (file: File | undefined) => {
    if (!file) return;
    const invalid = validatePhotoFile(file);
    setPhotoError(invalid ?? "");
    if (!invalid) setPhotoChange({ kind: "replace", file });
    if (photoInputRef.current) photoInputRef.current.value = "";
  };

  const handlePhotoRemoved = () => {
    setPhotoError("");
    setPhotoChange(currentPhoto ? { kind: "remove" } : { kind: "keep" });
  };

  const needsPricing = requiresPricing(formData.product_type);

  const sku = skuFieldValue(
    skuField,
    {
      name: formData.name,
      productType: formData.product_type,
      area: hasResponsibility ? responsibilityArea : "",
    },
    takenSkus
  );

  useEffect(() => {
    if (product) {
      setFormData({
        name: product.name || "",
        category: product.category || "",
        product_type: product.product_type || "SELLABLE",
        unit_of_measure: product.unit_of_measure || "unit",
        vat: fractionToPercentage(product.vat),
        ico: fractionToPercentage(product.ico),
        description: product.description || "",
        total_price_with_taxes:
          product.total_price_with_taxes?.toString() || "",
      });
      setSkuField(initialSkuField(product.sku || ""));
    }
  }, [product]);

  // Fetch categories on mount
  useEffect(() => {
    const fetchCategories = async () => {
      try {
        const fetchedCategories = await productsApi.getCategories();
        setCategories(fetchedCategories);
      } catch (error) {
        console.error("Error fetching categories:", error);
      }
    };
    fetchCategories();
  }, []);

  // Close suggestions when clicking outside
  useEffect(() => {
    const handleClickOutside = (event: MouseEvent) => {
      if (
        categoryInputRef.current &&
        !categoryInputRef.current.contains(event.target as Node) &&
        suggestionsRef.current &&
        !suggestionsRef.current.contains(event.target as Node)
      ) {
        setShowCategorySuggestions(false);
      }
    };

    document.addEventListener("mousedown", handleClickOutside);
    return () => {
      document.removeEventListener("mousedown", handleClickOutside);
    };
  }, []);

  // Sync responsibility fields from the product's embedded responsibility.
  // Reads come embedded in the product payload, so no separate fetch is needed.
  useEffect(() => {
    const responsibility = product?.preparation_responsibility;
    setHasResponsibility(!!responsibility);
    setResponsibilityArea(responsibility?.area || "");
    setResponsibilityPriority(responsibility?.priority?.toString() || "0");
    setAvailableToAgent(initialAgentAvailability(product));
  }, [product]);

  // Filter categories based on input
  const filteredCategories = categories.filter((category) =>
    category.toLowerCase().includes(formData.category.toLowerCase())
  );

  const handleCategorySelect = (category: string) => {
    handleChange("category", category);
    setShowCategorySuggestions(false);
  };

  const validate = (): boolean => {
    const newErrors: Record<string, string> = {};

    // Name: required, min=1, max=255
    if (!formData.name.trim()) {
      newErrors.name = "El nombre del producto es requerido";
    } else if (formData.name.length > 255) {
      newErrors.name =
        "El nombre del producto debe tener 255 caracteres o menos";
    }

    // Category: required, min=1, max=100
    if (!formData.category.trim()) {
      newErrors.category = "La categoría es requerida";
    } else if (formData.category.length > 100) {
      newErrors.category = "La categoría debe tener 100 caracteres o menos";
    }

    // Product Type: required
    if (!formData.product_type) {
      newErrors.product_type = "El tipo de producto es requerido";
    }

    // Unit of Measure: required
    if (!formData.unit_of_measure) {
      newErrors.unit_of_measure = "La unidad de medida es requerida";
    }

    // SKU: required, min=1, max=255
    if (!sku.trim()) {
      newErrors.sku = "El SKU es requerido";
    } else if (sku.length > 255) {
      newErrors.sku = "El SKU debe tener 255 caracteres o menos";
    }

    // Product Responsibility Validation
    if (hasResponsibility) {
      // Area: required, min=1, max=255
      if (!responsibilityArea.trim()) {
        newErrors.responsibility_area = "El área de preparación es requerida";
      } else if (responsibilityArea.length > 255) {
        newErrors.responsibility_area = "El área debe tener 255 caracteres o menos";
      }

      // Priority: required, must be valid level (0-3)
      if (!responsibilityPriority.trim()) {
        newErrors.responsibility_priority = "El nivel de prioridad es requerido";
      } else {
        const priority = parseInt(responsibilityPriority);
        if (isNaN(priority) || priority < 0 || priority > 3) {
          newErrors.responsibility_priority = "El nivel de prioridad debe estar entre 0 y 3";
        }
      }
    }

    // Price fields only required if product type requires pricing
    if (needsPricing) {
      // VAT: required, gte=0 (as string)
      if (!formData.vat.trim()) {
        newErrors.vat = "El IVA es requerido";
      } else {
        const vat = parseFloat(formData.vat);
        if (isNaN(vat) || vat < 0) {
          newErrors.vat = "El IVA debe ser un número válido mayor o igual a 0";
        }
      }

      // ICO: required, gte=0 (as string)
      if (!formData.ico.trim()) {
        newErrors.ico = "El ICO es requerido";
      } else {
        const ico = parseFloat(formData.ico);
        if (isNaN(ico) || ico < 0) {
          newErrors.ico = "El ICO debe ser un número válido mayor o igual a 0";
        }
      }

      // TotalPriceWithTaxes: required, gt=0 (as string)
      if (!formData.total_price_with_taxes.trim()) {
        newErrors.total_price_with_taxes =
          "El precio total con impuestos es requerido";
      } else {
        const totalPriceWithTaxes = parseFloat(formData.total_price_with_taxes);
        if (isNaN(totalPriceWithTaxes) || totalPriceWithTaxes <= 0) {
          newErrors.total_price_with_taxes =
            "El precio total con impuestos debe ser un número válido mayor a 0";
        }
      }
    }

    setErrors(newErrors);
    return Object.keys(newErrors).length === 0;
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();

    if (!validate()) {
      return;
    }

    // Build submit data
    const submitData: CreateProductRequest | UpdateProductRequest = {
      name: formData.name.trim(),
      category: formData.category.trim(),
      product_type: formData.product_type,
      unit_of_measure: formData.unit_of_measure,
      sku: sku.trim(),
      // Reconciled atomically by the backend: object = create/update, null = remove.
      preparation_responsibility: hasResponsibility
        ? {
            area: responsibilityArea.trim(),
            priority: parseInt(responsibilityPriority),
          }
        : null,
    };

    // Add optional description if provided
    if (formData.description.trim()) {
      submitData.description = formData.description.trim();
    }

    // Add price fields only if product type requires pricing
    if (needsPricing) {
      submitData.vat = formData.vat.trim();
      submitData.ico = formData.ico.trim();
      submitData.taxes_format = "percentage";
      submitData.total_price_with_taxes = formData.total_price_with_taxes.trim();
    }

    // Persist the product and its responsibility in a single atomic request.
    await onSubmit(
      withAgentAvailability(submitData, showAgentAvailability, availableToAgent),
      showPhoto ? photoChange : { kind: "keep" }
    );
  };

  const handleChange = (field: string, value: string) => {
    setFormData((prev) => ({ ...prev, [field]: value }));
    // Clear error when user starts typing
    if (errors[field]) {
      setErrors((prev) => {
        const newErrors = { ...prev };
        delete newErrors[field];
        return newErrors;
      });
    }
  };

  return (
    <Modal
      open
      onClose={onCancel}
      title={product ? "Editar Producto" : "Crear Nuevo Producto"}
      size="lg"
      footer={
        <>
          <Button variant="secondary" onClick={onCancel} disabled={isLoading}>
            Cancelar
          </Button>
          <Button type="submit" form="product-form" disabled={isLoading}>
            {isLoading ? "Guardando..." : product ? "Actualizar" : "Crear"}
          </Button>
        </>
      }
    >
      <form
        id="product-form"
        onSubmit={handleSubmit}
        style={{ display: "flex", flexDirection: "column", gap: "1.25rem" }}
      >
        {/* Name */}
        <Input
          label="Nombre del Producto *"
          type="text"
          value={formData.name}
          onChange={(e) => handleChange("name", e.target.value)}
          error={errors.name}
          placeholder="Ingresa el nombre del producto"
          maxLength={255}
        />

        {/* Category with Autocomplete */}
        <div style={{ position: "relative" }}>
          <Input
            ref={categoryInputRef}
            label="Categoría *"
            type="text"
            value={formData.category}
            onChange={(e) => {
              handleChange("category", e.target.value);
              setShowCategorySuggestions(true);
            }}
            onFocus={() => setShowCategorySuggestions(true)}
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                setShowCategorySuggestions(false);
              }
            }}
            error={errors.category}
            placeholder="Ingresa la categoría"
            maxLength={100}
            autoComplete="off"
          />
          {/* Category Suggestions Dropdown */}
          {showCategorySuggestions && filteredCategories.length > 0 && formData.category && (
            <div
              ref={suggestionsRef}
              style={{
                position: "absolute",
                top: "100%",
                left: 0,
                right: 0,
                backgroundColor: "var(--color-surface)",
                border: "1px solid var(--color-border)",
                borderRadius: "var(--radius-sm)",
                boxShadow: "var(--shadow-md)",
                maxHeight: "200px",
                overflowY: "auto",
                zIndex: 10,
                marginTop: "0.25rem",
              }}
            >
              {filteredCategories.map((category, index) => (
                <div
                  key={index}
                  onClick={() => handleCategorySelect(category)}
                  style={{
                    padding: "0.75rem",
                    cursor: "pointer",
                    borderBottom:
                      index < filteredCategories.length - 1
                        ? "1px solid var(--color-border)"
                        : "none",
                    backgroundColor: "var(--color-surface)",
                    color: "var(--color-text-primary)",
                    transition: "background-color var(--transition-fast)",
                  }}
                  onMouseEnter={(e) => {
                    e.currentTarget.style.backgroundColor = "var(--color-surface-hover)";
                  }}
                  onMouseLeave={(e) => {
                    e.currentTarget.style.backgroundColor = "var(--color-surface)";
                  }}
                >
                  {category}
                </div>
              ))}
            </div>
          )}
        </div>

        {/* Product Type and Unit of Measure - Side by Side */}
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "1fr 1fr",
            gap: "1rem",
          }}
        >
          <Select
            label="Tipo de Producto *"
            value={formData.product_type}
            onChange={(e) => handleChange("product_type", e.target.value)}
            error={errors.product_type}
          >
            {PRODUCT_TYPES.map((type) => (
              <option key={type.value} value={type.value}>
                {type.label}
              </option>
            ))}
          </Select>

          <Select
            label="Unidad de Medida *"
            value={formData.unit_of_measure}
            onChange={(e) => handleChange("unit_of_measure", e.target.value)}
            error={errors.unit_of_measure}
          >
            {UNITS_OF_MEASURE.map((unit) => (
              <option key={unit.value} value={unit.value}>
                {unit.label}
              </option>
            ))}
          </Select>
        </div>

        {/* SKU */}
        <Input
          label="SKU *"
          type="text"
          value={sku}
          onChange={(e) => {
            const value = e.target.value;
            setSkuField((prev) => typeSku(prev, value));
            if (errors.sku) {
              setErrors((prev) => {
                const next = { ...prev };
                delete next.sku;
                return next;
              });
            }
          }}
          error={errors.sku}
          placeholder="Ingresa el SKU"
          maxLength={255}
        />

        {/* Product Responsibility Section */}
        <div
          style={{
            padding: "1rem",
            backgroundColor: "var(--color-bg)",
            borderRadius: "var(--radius-sm)",
            border: "1px solid var(--color-border)",
          }}
        >
          <h3
            style={{
              margin: "0 0 1rem 0",
              fontSize: "1rem",
              fontWeight: "600",
              color: "var(--color-text-secondary)",
            }}
          >
            Responsabilidad de Preparación
          </h3>

          {/* Checkbox */}
              <div style={{ marginBottom: "1rem" }}>
                <label
                  style={{
                    display: "flex",
                    alignItems: "center",
                    cursor: "pointer",
                    gap: "0.5rem",
                  }}
                >
                  <input
                    type="checkbox"
                    checked={hasResponsibility}
                    onChange={(e) => {
                      setHasResponsibility(e.target.checked);
                      // Clear errors when toggling
                      if (!e.target.checked) {
                        setErrors((prev) => {
                          const newErrors = { ...prev };
                          delete newErrors.responsibility_area;
                          delete newErrors.responsibility_priority;
                          return newErrors;
                        });
                      }
                    }}
                    style={{
                      width: "1.25rem",
                      height: "1.25rem",
                      cursor: "pointer",
                      accentColor: "var(--color-primary)",
                    }}
                  />
                  <span style={{ color: "var(--color-text-primary)", fontWeight: "500" }}>
                    Este producto requiere preparación
                  </span>
                </label>
              </div>

              {/* Area and Priority - Only shown when checkbox is checked */}
              {hasResponsibility && (
                <>
                  {/* Info text */}
                  <div
                    style={{
                      marginBottom: "1rem",
                      padding: "0.75rem",
                      backgroundColor: "var(--color-primary-light)",
                      borderRadius: "var(--radius-sm)",
                      border: "1px solid var(--color-primary)",
                      color: "var(--color-text-primary)",
                      fontSize: "0.875rem",
                    }}
                  >
                    Define qué área es responsable de preparar este producto y su nivel de prioridad. A mayor prioridad, menor tiempo de entrega.
                  </div>

                  <div
                    style={{
                      display: "grid",
                      gridTemplateColumns: "1fr 1fr",
                      gap: "1rem",
                    }}
                  >
                    {/* Area Dropdown */}
                    <Select
                      label="Área de Preparación *"
                      value={responsibilityArea}
                      onChange={(e) => {
                        setResponsibilityArea(e.target.value);
                        // Clear error when user changes value
                        if (errors.responsibility_area) {
                          setErrors((prev) => {
                            const newErrors = { ...prev };
                            delete newErrors.responsibility_area;
                            return newErrors;
                          });
                        }
                      }}
                      error={errors.responsibility_area}
                    >
                      <option value="">Selecciona un área</option>
                      {PREPARATION_AREAS.map((area) => (
                        <option key={area.value} value={area.value}>
                          {area.label}
                        </option>
                      ))}
                    </Select>

                    {/* Priority Dropdown */}
                    <Select
                      label="Nivel de Prioridad *"
                      value={responsibilityPriority}
                      onChange={(e) => {
                        setResponsibilityPriority(e.target.value);
                        // Clear error when user changes value
                        if (errors.responsibility_priority) {
                          setErrors((prev) => {
                            const newErrors = { ...prev };
                            delete newErrors.responsibility_priority;
                            return newErrors;
                          });
                        }
                      }}
                      error={errors.responsibility_priority}
                    >
                      {PRIORITY_LEVELS.map((level) => (
                        <option key={level.value} value={level.value.toString()}>
                          {level.label}
                        </option>
                      ))}
                    </Select>
                  </div>
                </>
              )}
        </div>

        {showAgentAvailability && (
          <label
            style={{
              display: "flex",
              alignItems: "center",
              cursor: "pointer",
              gap: "0.5rem",
            }}
          >
            <input
              type="checkbox"
              checked={availableToAgent}
              onChange={(e) => setAvailableToAgent(e.target.checked)}
              style={{
                width: "1.25rem",
                height: "1.25rem",
                cursor: "pointer",
                accentColor: "var(--color-primary)",
              }}
            />
            <span style={{ color: "var(--color-text-primary)", fontWeight: "500" }}>
              Disponible para el agente (domicilios y para llevar)
            </span>
          </label>
        )}

        {showPhoto && (
          <div style={{ display: "flex", flexDirection: "column", gap: "0.5rem" }}>
            <span style={{ color: "var(--color-text-primary)", fontWeight: "500" }}>Foto</span>
            {shownPhoto && (
              // eslint-disable-next-line @next/next/no-img-element -- a signed S3 redirect or a local blob URL, neither optimizable
              <img
                src={shownPhoto}
                alt=""
                style={{ width: "160px", borderRadius: "var(--radius-sm)", border: "1px solid var(--color-border)" }}
              />
            )}
            <div style={{ display: "flex", alignItems: "center", gap: "0.5rem", flexWrap: "wrap" }}>
              <input
                ref={photoInputRef}
                type="file"
                accept="image/jpeg,image/png"
                onChange={(e) => handlePhotoChosen(e.target.files?.[0])}
              />
              {shownPhoto && (
                <Button type="button" variant="secondary" onClick={handlePhotoRemoved}>
                  Quitar foto
                </Button>
              )}
            </div>
            {(photoError || photoSubmitError) && (
              <span style={{ color: "var(--color-danger)", fontSize: "0.875rem" }}>{photoError || photoSubmitError}</span>
            )}
          </div>
        )}

        {/* Pricing Section - Only shown for sellable products */}
        {needsPricing && (
          <div
            style={{
              padding: "1rem",
              backgroundColor: "var(--color-bg)",
              borderRadius: "var(--radius-sm)",
              border: "1px solid var(--color-border)",
              display: "flex",
              flexDirection: "column",
              gap: "1rem",
            }}
          >
            <h3
              style={{
                margin: 0,
                fontSize: "1rem",
                fontWeight: "600",
                color: "var(--color-text-secondary)",
              }}
            >
              Información de Precios
            </h3>

            {/* Price Total */}
            <Input
              label="Precio Total con Impuestos *"
              type="text"
              value={formData.total_price_with_taxes}
              onChange={(e) =>
                handleChange("total_price_with_taxes", e.target.value)
              }
              error={errors.total_price_with_taxes}
              placeholder="0.00"
            />

            {/* VAT and ICO - Side by Side */}
            <div
              style={{
                display: "grid",
                gridTemplateColumns: "1fr 1fr",
                gap: "1rem",
              }}
            >
              <Input
                label="IVA (%) *"
                type="text"
                value={formData.vat}
                onChange={(e) => handleChange("vat", e.target.value)}
                error={errors.vat}
                placeholder="19"
              />

              <Input
                label="ICO (%) *"
                type="text"
                value={formData.ico}
                onChange={(e) => handleChange("ico", e.target.value)}
                error={errors.ico}
                placeholder="8"
              />
            </div>
          </div>
        )}

        {/* Info message for ingredients */}
        {!needsPricing && (
          <div
            style={{
              padding: "1rem",
              backgroundColor: "var(--color-primary-light)",
              borderRadius: "var(--radius-sm)",
              border: "1px solid var(--color-primary)",
              color: "var(--color-text-primary)",
              fontSize: "0.875rem",
            }}
          >
            Los ingredientes no requieren información de precios ya que no se venden directamente.
          </div>
        )}

        {/* Recipe / ingredient management — only for composite products.
            The recipe endpoints are keyed by product id, so the product must be
            saved as COMPOSITE before its recipe can be edited. */}
        {formData.product_type === "COMPOSITE" &&
          (product && product.product_type === "COMPOSITE" ? (
            <>
              <IngredientsEditor product={product} />
              <OptionSlotsEditor product={product} />
            </>
          ) : (
            <div
              style={{
                padding: "1rem",
                backgroundColor: "var(--color-primary-light)",
                borderRadius: "var(--radius-sm)",
                border: "1px solid var(--color-primary)",
                color: "var(--color-text-primary)",
                fontSize: "0.875rem",
              }}
            >
              Guarda el producto como “Compuesto” para gestionar su receta de
              ingredientes.
            </div>
          ))}

        {/* Description */}
        <Textarea
          label="Descripción"
          value={formData.description}
          onChange={(e) => handleChange("description", e.target.value)}
          error={errors.description}
          placeholder="Ingresa la descripción del producto (opcional)"
        />
      </form>
    </Modal>
  );
}
