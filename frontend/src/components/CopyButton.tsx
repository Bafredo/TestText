import { useState } from "react";

type CopyButtonProps = {
  value: string;
  label?: string;
};

export function CopyButton({ value, label = "Copy" }: CopyButtonProps) {
  const [copied, setCopied] = useState(false);

  async function handleCopy() {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch (error) {
      console.error("copy failed", error);
    }
  }

  return (
    <button className="ghost-button ghost-button--small" onClick={() => void handleCopy()} type="button">
      {copied ? "Copied" : label}
    </button>
  );
}
