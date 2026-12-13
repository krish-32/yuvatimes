/**
 * Utilities for converting ZPL to a PDF (via Labelary) and sharing the
 * resulting file to third-party apps on the user's device using the
 * Web Share API (navigator.share).
 */

import { DEFAULT_LABEL_SIZE, LABELARY_LABELS_URL } from "../constants";

/**
 * Convert a ZPL string to a PDF Blob via the Labelary rendering API.
 * @param {string} zpl - The ZPL command string.
 * @param {string} [size=DEFAULT_LABEL_SIZE] - Label size in inches (WxH), e.g. "2x1".
 * @returns {Promise<Blob>} The rendered PDF as a Blob.
 */
export async function zplToPdfBlob(zpl, size = DEFAULT_LABEL_SIZE) {
  const response = await fetch(`${LABELARY_LABELS_URL}${size}/`, {
    method: "POST",
    headers: {
      Accept: "application/pdf",
      "Content-Type": "application/x-www-form-urlencoded",
    },
    body: zpl,
  });

  if (!response.ok) {
    throw new Error("Could not create the label preview. Please try again.");
  }

  return response.blob();
}

/**
 * Check whether the Web Share API can share files on this device/browser.
 * @returns {boolean}
 */
export function canShareFiles() {
  if (
    typeof navigator === "undefined" ||
    !navigator.share ||
    !navigator.canShare
  ) {
    return false;
  }
  try {
    return navigator.canShare({
      files: [new File(["x"], "x.pdf", { type: "application/pdf" })],
    });
  } catch {
    return false;
  }
}

/**
 * Share a PDF Blob to third-party apps via the Web Share API.
 * @param {Blob} blob - The PDF Blob to share.
 * @param {string} filename - The suggested filename (e.g. "barcodes.pdf").
 * @returns {Promise<void>}
 */
export async function sharePdf(blob, filename) {
  if (typeof navigator === "undefined" || !navigator.share) {
    throw new Error("Sharing isn't supported on this device or browser.");
  }

  const file = new File([blob], filename, { type: "application/pdf" });

  if (navigator.canShare && !navigator.canShare({ files: [file] })) {
    throw new Error("This device can't share PDF files.");
  }

  await navigator.share({
    files: [file],
    title: filename,
  });
}
