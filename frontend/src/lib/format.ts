export function formatKES(value: number): string {
  return new Intl.NumberFormat("en-KE", {
    style: "currency",
    currency: "KES",
    maximumFractionDigits: 0
  }).format(value);
}

export function formatDate(value?: string): string {
  if (!value) {
    return "n/a";
  }
  return new Intl.DateTimeFormat("en-KE", {
    dateStyle: "medium",
    timeStyle: "short"
  }).format(new Date(value));
}

export function formatShortDate(value?: string): string {
  if (!value) {
    return "n/a";
  }
  return new Intl.DateTimeFormat("en-KE", {
    month: "short",
    day: "numeric"
  }).format(new Date(value));
}
