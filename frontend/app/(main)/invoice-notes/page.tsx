import InvoiceNotesPageClient from "@/components/invoice-notes/InvoiceNotesPageClient";

export default async function InvoiceNotesPage({
  searchParams,
}: {
  searchParams: Promise<{ bill_id?: string | string[] }>;
}) {
  const { bill_id } = await searchParams;
  const billId = typeof bill_id === "string" && bill_id ? bill_id : undefined;
  return <InvoiceNotesPageClient key={billId ?? "all"} billId={billId} />;
}
