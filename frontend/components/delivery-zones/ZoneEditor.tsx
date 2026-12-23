"use client";

import { useState } from "react";
import type { ZoneBoundary } from "@/types/deliveryZone";
import { Button, Card, CardBody, Input, Textarea } from "@/components/ui";
import type { BorderTrace } from "@/lib/deliveryZones/borderTrace";
import {
  describeBoundary,
  formatBoundary,
  geojsonIoUrl,
  parseBoundaryText,
} from "@/lib/deliveryZones/geojson";
import type { ZoneOverlap } from "@/lib/deliveryZones/overlap";
import { parseDeliveryFeeInput, parseICOPercentInput } from "@/lib/deliveryZones/fee";

interface ZoneEditorProps {
  isNew: boolean;
  name: string;
  active: boolean;
  deliveryFee: string;
  /** The ICO rate as a percent, as typed. */
  icoPercent: string;
  boundary: ZoneBoundary | null;
  onNameChange: (name: string) => void;
  onDeliveryFeeChange: (fee: string) => void;
  onICOPercentChange: (percent: string) => void;
  onActiveChange: (active: boolean) => void;
  /** A boundary that came from outside the map (pasted GeoJSON). */
  onBoundaryImport: (boundary: ZoneBoundary) => void;
  /** Receives the fee and the rate (a fraction) as the API wants them. */
  onSave: (deliveryFee: string, icoRate: string) => void;
  onCancel: () => void;
  isSaving: boolean;
  overlaps: ZoneOverlap[];
  sizeError: string;
  saveBlocked: boolean;
  trace: BorderTrace | null;
  traceError: string;
  canTrace: boolean;
  onTraceStart: () => void;
  onTraceSwitchSide: () => void;
  onTraceUndo: () => void;
  onTraceClose: () => void;
  onTraceCancel: () => void;
}

const TRACE_INSTRUCTIONS: Record<BorderTrace["step"], string> = {
  start: "Haz clic en el pin donde empieza el lado compartido.",
  end: "Ahora haz clic en el pin donde termina, en el mismo borde.",
  corners:
    "Haz clic en el mapa para agregar las demás esquinas y cierra la zona.",
};

export default function ZoneEditor({
  isNew,
  name,
  active,
  deliveryFee,
  icoPercent,
  boundary,
  onNameChange,
  onDeliveryFeeChange,
  onICOPercentChange,
  onActiveChange,
  onBoundaryImport,
  onSave,
  onCancel,
  isSaving,
  overlaps,
  sizeError,
  saveBlocked,
  trace,
  traceError,
  canTrace,
  onTraceStart,
  onTraceSwitchSide,
  onTraceUndo,
  onTraceClose,
  onTraceCancel,
}: ZoneEditorProps) {
  // null = mirror the map; a string = the user's unapplied edit.
  const [typedText, setTypedText] = useState<string | null>(null);
  const textDirty = typedText !== null;
  const geojsonText = typedText ?? (boundary ? formatBoundary(boundary) : "");
  const [importError, setImportError] = useState("");
  const [nameError, setNameError] = useState("");
  const [feeError, setFeeError] = useState("");
  const [rateError, setRateError] = useState("");

  const handleImport = () => {
    const result = parseBoundaryText(geojsonText);
    if (!result.ok) {
      setImportError(result.error);
      return;
    }
    setImportError("");
    setTypedText(null);
    onBoundaryImport(result.boundary);
  };

  const handleSave = () => {
    const trimmed = name.trim();
    if (!trimmed) {
      setNameError("El nombre es requerido");
      return;
    }
    if (trimmed.length > 100) {
      setNameError("El nombre debe tener 100 caracteres o menos");
      return;
    }
    setNameError("");
    const fee = parseDeliveryFeeInput(deliveryFee);
    if (!fee.ok) {
      setFeeError(fee.error);
      return;
    }
    setFeeError("");
    const rate = parseICOPercentInput(icoPercent);
    if (!rate.ok) {
      setRateError(rate.error);
      return;
    }
    setRateError("");
    onSave(fee.value, rate.value);
  };

  return (
    <Card>
      <CardBody>
        <div style={{ display: "flex", flexDirection: "column", gap: "1rem" }}>
          <h2
            style={{
              margin: 0,
              fontSize: "1.125rem",
              fontWeight: 600,
              color: "var(--color-text-primary)",
            }}
          >
            {isNew ? "Nueva zona" : "Editar zona"}
          </h2>

          <Input
            label="Nombre *"
            value={name}
            onChange={(e) => {
              onNameChange(e.target.value);
              if (nameError) setNameError("");
            }}
            error={nameError}
            placeholder="Ej: Centro"
            maxLength={100}
          />

          <Input
            label="Tarifa de domicilio (COP)"
            value={deliveryFee}
            onChange={(e) => {
              onDeliveryFeeChange(e.target.value);
              if (feeError) setFeeError("");
            }}
            error={feeError}
            helper={`Precio final, incluye impoconsumo (${icoPercent.trim() || "?"}%). Vacío o 0 = domicilio gratis. Solo aplica a las órdenes nuevas.`}
            placeholder="Ej: 5000"
            inputMode="decimal"
          />

          <Input
            label="ICO (%)"
            value={icoPercent}
            onChange={(e) => {
              onICOPercentChange(e.target.value);
              if (rateError) setRateError("");
            }}
            error={rateError}
            helper="Impoconsumo incluido en la tarifa. Solo aplica a las órdenes nuevas."
            placeholder="Ej: 8"
            inputMode="decimal"
          />

          <label
            style={{
              display: "flex",
              alignItems: "center",
              gap: "0.5rem",
              fontSize: "0.875rem",
              color: "var(--color-text-primary)",
              cursor: "pointer",
            }}
          >
            <input
              type="checkbox"
              checked={active}
              onChange={(e) => onActiveChange(e.target.checked)}
            />
            Activa (acepta domicilios)
          </label>

          <div
            style={{
              padding: "0.75rem",
              borderRadius: "var(--radius-sm)",
              backgroundColor: "var(--color-secondary-50)",
              fontSize: "0.8125rem",
              color: "var(--color-text-secondary)",
              lineHeight: 1.5,
            }}
          >
            <strong style={{ color: "var(--color-text-primary)" }}>
              Dibuja en el mapa
            </strong>{" "}
            con la barra de la izquierda: polígono o rectángulo para el área,
            el modo <em>editar</em> para mover vértices y <em>cortar</em> para
            excluir un sector dentro de la zona.
            <div style={{ marginTop: "0.5rem", color: "var(--color-text-primary)" }}>
              {boundary ? describeBoundary(boundary) : "Sin área dibujada"}
            </div>
          </div>

          {canTrace && isNew && !boundary && !trace && (
            <Button variant="secondary" size="sm" onClick={onTraceStart}>
              Usar borde de otra zona
            </Button>
          )}

          {trace && (
            <div
              style={{
                display: "flex",
                flexDirection: "column",
                gap: "0.5rem",
                fontSize: "0.8125rem",
                color: "var(--color-text-primary)",
              }}
            >
              <div>{TRACE_INSTRUCTIONS[trace.step]}</div>
              {traceError && (
                <div style={{ color: "var(--color-danger)" }}>{traceError}</div>
              )}
              <div style={{ display: "flex", gap: "0.5rem", flexWrap: "wrap" }}>
                {trace.step === "corners" && (
                  <>
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={onTraceSwitchSide}
                      disabled={trace.corners.length > 0 || trace.sides.length < 2}
                    >
                      Cambiar de lado
                    </Button>
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={onTraceUndo}
                      disabled={trace.corners.length === 0}
                    >
                      Deshacer esquina
                    </Button>
                    <Button size="sm" onClick={onTraceClose}>
                      Cerrar zona
                    </Button>
                  </>
                )}
                <Button variant="ghost" size="sm" onClick={onTraceCancel}>
                  Cancelar borde
                </Button>
              </div>
            </div>
          )}

          <details>
            <summary
              style={{
                cursor: "pointer",
                fontSize: "0.875rem",
                color: "var(--color-text-secondary)",
              }}
            >
              GeoJSON (pegar desde geojson.io)
            </summary>
            <div
              style={{
                display: "flex",
                flexDirection: "column",
                gap: "0.5rem",
                marginTop: "0.75rem",
              }}
            >
              <Textarea
                value={geojsonText}
                onChange={(e) => {
                  setTypedText(e.target.value);
                  if (importError) setImportError("");
                }}
                error={importError}
                rows={8}
                spellCheck={false}
                placeholder='{"type": "Polygon", "coordinates": [[[lng, lat], ...]]}'
                style={{ fontFamily: "monospace", fontSize: "0.75rem" }}
              />
              <p
                style={{
                  margin: 0,
                  fontSize: "0.75rem",
                  color: "var(--color-text-muted)",
                }}
              >
                Acepta una geometría, un Feature o un FeatureCollection.
                Posiciones en orden [longitud, latitud].
              </p>
              <div style={{ display: "flex", gap: "0.5rem", flexWrap: "wrap" }}>
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={handleImport}
                  disabled={!textDirty || trace !== null}
                >
                  Aplicar al mapa
                </Button>
                {boundary && (
                  <a
                    href={geojsonIoUrl([{ name: name || "Zona", boundary, active }])}
                    target="_blank"
                    rel="noopener noreferrer"
                    style={{
                      fontSize: "0.875rem",
                      color: "var(--color-primary)",
                      alignSelf: "center",
                    }}
                  >
                    Abrir en geojson.io ↗
                  </a>
                )}
              </div>
            </div>
          </details>

          {(sizeError || overlaps.length > 0) && (
            <div
              style={{
                padding: "0.75rem",
                borderRadius: "var(--radius-sm)",
                backgroundColor: "var(--color-danger-light)",
                color: "var(--color-danger)",
                fontSize: "0.8125rem",
                lineHeight: 1.5,
                overflowWrap: "anywhere",
              }}
            >
              {sizeError && <div>{sizeError}</div>}
              {overlaps.length > 0 && (
                <div>
                  Se cruza con: {overlaps.map((o) => o.zoneName).join(", ")}. Las
                  zonas activas no pueden cruzarse.
                </div>
              )}
            </div>
          )}

          <div style={{ display: "flex", gap: "0.5rem", justifyContent: "flex-end" }}>
            <Button variant="secondary" onClick={onCancel} disabled={isSaving}>
              Cancelar
            </Button>
            <Button
              onClick={handleSave}
              disabled={
                isSaving || !boundary || trace !== null || saveBlocked
              }
            >
              {isSaving ? "Guardando..." : isNew ? "Crear zona" : "Guardar"}
            </Button>
          </div>
        </div>
      </CardBody>
    </Card>
  );
}
