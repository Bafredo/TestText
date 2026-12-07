import { useEffect, useState } from "react";
import QRCode from "qrcode";

type CouponQRCodeProps = {
  value: string;
  alt: string;
};

export function CouponQRCode({ value, alt }: CouponQRCodeProps) {
  const [dataURL, setDataURL] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;

    void (async () => {
      try {
        const nextURL = await QRCode.toDataURL(value, {
          errorCorrectionLevel: "M",
          margin: 1,
          width: 220,
        });
        if (!cancelled) {
          setDataURL(nextURL);
        }
      } catch {
        if (!cancelled) {
          setDataURL(null);
        }
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [value]);

  return dataURL ? (
    <img className="qr-image" src={dataURL} alt={alt} />
  ) : (
    <div className="callout">QR code unavailable right now.</div>
  );
}
