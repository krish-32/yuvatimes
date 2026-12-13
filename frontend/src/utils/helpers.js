/**
 * Generates a random UUID, falling back to Math.random when crypto.randomUUID is unavailable.
 * @returns {string}
 */
export function generateUUID() {
  if (typeof crypto !== "undefined" && crypto.randomUUID) {
    return crypto.randomUUID();
  }
  return "xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx".replace(/[xy]/g, (char) => {
    const nibble = (Math.random() * 16) | 0;
    const value = char === "x" ? nibble : (nibble & 0x3) | 0x8;
    return value.toString(16);
  });
}

/**
 * Returns the list from an API response, which may be a bare array or wrapped in `data`.
 * @param {Array|{data?: Array}} response
 * @returns {Array}
 */
export function unwrapList(response) {
  return Array.isArray(response) ? response : response.data || [];
}

/**
 * Rounds an amount in paise to the nearest whole rupee; 50 paise or more rounds up.
 * Matches the rounding applied by the server during checkout.
 * @param {number} paise - Non-negative whole paise.
 * @returns {number} Rounded amount in paise.
 */
export function roundToRupeePaise(paise) {
  return Math.floor((paise + 50) / 100) * 100;
}
