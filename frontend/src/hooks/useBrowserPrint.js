import { useState, useRef, useEffect } from "react";

const DPMM = 8; // 203 dpi printers render 8 dots per mm.
const LABELARY_BASE = "https://api.labelary.com/v1/printers/8dpmm/labels";

/**
 * Read the label size in mm from a ZPL string's ^PW (width, dots) and ^LL
 * (length, dots) values. Falls back to 48x24mm when absent.
 */
export function labelSizeMMFromZpl(zpl) {
  const w = /\^PW(\d+)/.exec(zpl);
  const l = /\^LL(\d+)/.exec(zpl);
  const widthMM = w ? Number(w[1]) / DPMM : 48;
  const heightMM = l ? Number(l[1]) / DPMM : 24;
  return { widthMM, heightMM };
}

/**
 * Split a ZPL string into its ^XA...^XZ label blocks, so each physical label
 * is rendered as its own page.
 */
export function splitZplLabels(zpl) {
  return (zpl.match(/\^XA[\s\S]*?\^XZ/g) || [zpl]).map((s) => s.trim());
}

/**
 * Custom hook for printing ZPL through the browser print dialog. Each label is
 * rendered by Labelary as a PNG at its exact physical size, and each PNG is
 * placed on a page of the same size, so the browser does not centre the label
 * on a default paper size.
 */
export function useBrowserPrint() {
  const [isPrinting, setIsPrinting] = useState(false);
  const [printerError, setPrinterError] = useState(null);
  const iframeRef = useRef(null);

  // Remove any previous print frame when the hook unmounts.
  useEffect(() => {
    return () => {
      if (iframeRef.current) {
        iframeRef.current.remove();
        iframeRef.current = null;
      }
    };
  }, []);

  // Fetch one label as a PNG at its exact physical size.
  const fetchLabelPng = async (labelZpl, widthMM, heightMM) => {
    const widthIn = (widthMM / 25.4).toFixed(4);
    const heightIn = (heightMM / 25.4).toFixed(4);
    const response = await fetch(
      `${LABELARY_BASE}/${widthIn}x${heightIn}/0/`,
      {
        method: "POST",
        headers: {
          Accept: "image/png",
          "Content-Type": "application/x-www-form-urlencoded",
        },
        body: labelZpl,
      },
    );
    if (!response.ok) {
      throw new Error(`Labelary API failed with status: ${response.status}`);
    }
    const blob = await response.blob();
    return URL.createObjectURL(blob);
  };

  const printZpl = async (zplString) => {
    setIsPrinting(true);
    setPrinterError(null);

    try {
      if (iframeRef.current) {
        iframeRef.current.remove();
        iframeRef.current = null;
      }

      const labels = splitZplLabels(zplString);
      const { widthMM, heightMM } = labelSizeMMFromZpl(labels[0]);

      // Render every label as an exact-size PNG.
      const pngUrls = [];
      for (const label of labels) {
        const { widthMM: w, heightMM: h } = labelSizeMMFromZpl(label);
        pngUrls.push(await fetchLabelPng(label, w, h));
      }

      // Build a print document: one page per label, page size equal to the
      // label size, no margins, so the printer sees the exact sticker size.
      const pages = pngUrls
        .map(
          (url) =>
            `<div class="page"><img src="${url}" alt="label" /></div>`,
        )
        .join("");
      const html = `<!doctype html><html><head><meta charset="utf-8">
<style>
  @page { size: ${widthMM}mm ${heightMM}mm; margin: 0; }
  html, body { margin: 0; padding: 0; }
  .page { width: ${widthMM}mm; height: ${heightMM}mm; overflow: hidden;
          page-break-after: always; }
  .page:last-child { page-break-after: auto; }
  img { display: block; width: ${widthMM}mm; height: ${heightMM}mm; }
</style></head><body>${pages}</body></html>`;

      const blob = new Blob([html], { type: "text/html" });
      const docUrl = URL.createObjectURL(blob);

      const iframe = document.createElement("iframe");
      iframe.style.position = "fixed";
      iframe.style.right = "0";
      iframe.style.bottom = "0";
      iframe.style.width = "0";
      iframe.style.height = "0";
      iframe.style.border = "0";
      iframe.src = docUrl;
      iframeRef.current = iframe;

      iframe.onload = () => {
        setTimeout(() => {
          try {
            iframe.contentWindow?.focus();
            iframe.contentWindow?.print();
          } catch {
            // Print dialog blocked; the user can retry.
          }
        }, 500);
      };

      document.body.appendChild(iframe);
    } catch (err) {
      console.error(err);
      setPrinterError(err.message);
      throw err;
    } finally {
      setIsPrinting(false);
    }
  };

  return {
    isPrinting,
    printerError,
    printZpl,
  };
}
