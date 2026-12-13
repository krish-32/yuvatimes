/**
 * Product type, label size and form validation shared by the Inventory forms.
 * Length limits mirror the backend checks in handlers/handlers.go.
 */

export const PRODUCT_TYPES = ["Watch", "Clock", "Others"];
export const OTHERS_TYPE = "Others";

export const MAX_TYPE_LENGTH = 100;
export const MAX_QUANTITY = 500;

export const CLOCK_TYPE = "Clock";

// Brand and model character limits. Clock labels are smaller, so clocks allow fewer characters.
const BRAND_MODEL_LIMITS = {
  standard: { brand: 12, model: 11 },
  clock: { brand: 8, model: 11 },
};

/** Returns the brand and model character limits for a product type. */
export function getBrandModelLimits(productType) {
  return productType === CLOCK_TYPE
    ? BRAND_MODEL_LIMITS.clock
    : BRAND_MODEL_LIMITS.standard;
}

// ZPL reads ^ and ~ as command characters, so brand and model cannot contain them.
const ZPL_CONTROL_PATTERN = /[\^~]/;
const PRICE_PATTERN = /^\d+(\.\d{1,2})?$/;

// Label size (mm) per product type. Custom "Others" categories use the Others size.
const LABEL_SIZE_BY_TYPE = {
  watch: { widthMM: 48, heightMM: 24 },
  clock: { widthMM: 48, heightMM: 48 },
  others: { widthMM: 48, heightMM: 24 },
};

export function getLabelSizeForType(productType) {
  const key = (productType || "").trim().toLowerCase();
  return LABEL_SIZE_BY_TYPE[key] ?? LABEL_SIZE_BY_TYPE.others;
}

/** Converts a stored product type (e.g. "watch" or a custom category) into form fields. */
export function splitProductType(storedType = "") {
  const stored = storedType.trim();
  if (!stored) return { productType: "", customCategory: "" };
  const known = PRODUCT_TYPES.find(
    (type) =>
      type !== OTHERS_TYPE && type.toLowerCase() === stored.toLowerCase(),
  );
  if (known) return { productType: known, customCategory: "" };
  return { productType: OTHERS_TYPE, customCategory: stored };
}

/** Returns the product type string stored in the database for the form values. */
export function joinProductType({ productType, customCategory }) {
  return productType === OTHERS_TYPE ? customCategory.trim() : productType;
}

function getPriceError(value, label) {
  const text = String(value ?? "").trim();
  if (!text) {
    return `${label} is required.`;
  }
  if (!PRICE_PATTERN.test(text)) {
    return "Enter a price of 0 or more, with up to 2 decimal places.";
  }
  return null;
}

/**
 * Validates product form values. Returns an object keyed by field name;
 * an empty object means the form is valid.
 */
export function validateProductForm(form, { withQuantity = false } = {}) {
  const errors = {};

  if (!form.productType) {
    errors.productType = "Select a product type.";
  }

  if (form.productType === OTHERS_TYPE) {
    const category = form.customCategory.trim();
    const reserved = PRODUCT_TYPES.some(
      (type) => type.toLowerCase() === category.toLowerCase(),
    );
    if (!category) {
      errors.customCategory = "Enter a category for Others.";
    } else if (category.length > MAX_TYPE_LENGTH) {
      errors.customCategory = `Category must be ${MAX_TYPE_LENGTH} characters or fewer.`;
    } else if (reserved) {
      errors.customCategory = `"${category}" is already a product type. Choose it from the list instead.`;
    }
  }

  const limits = getBrandModelLimits(form.productType);

  const brand = form.brand.trim();
  if (!brand) {
    errors.brand = "Brand is required.";
  } else if (brand.length > limits.brand) {
    errors.brand = `Brand must be ${limits.brand} characters or fewer.`;
  } else if (ZPL_CONTROL_PATTERN.test(brand)) {
    errors.brand = "Brand cannot contain ^ or ~.";
  }

  const model = form.model.trim();
  if (!model) {
    errors.model = "Model is required.";
  } else if (model.length > limits.model) {
    errors.model = `Model must be ${limits.model} characters or fewer.`;
  } else if (ZPL_CONTROL_PATTERN.test(model)) {
    errors.model = "Model cannot contain ^ or ~.";
  }

  const purchasePriceError = getPriceError(
    form.purchasePrice,
    "Purchase price",
  );
  if (purchasePriceError) errors.purchasePrice = purchasePriceError;

  const sellingPriceError = getPriceError(form.sellingPrice, "Selling price");
  if (sellingPriceError) errors.sellingPrice = sellingPriceError;

  if (withQuantity) {
    const quantity = Number(form.quantity);
    if (
      !Number.isInteger(quantity) ||
      quantity < 1 ||
      quantity > MAX_QUANTITY
    ) {
      errors.quantity = `Quantity must be a whole number from 1 to ${MAX_QUANTITY}.`;
    }
  }

  return errors;
}
