/**
 * Product type, label size and form validation shared by the Inventory forms.
 * Length limits mirror the backend checks in handlers/handlers.go.
 */

export const PRODUCT_TYPES = ["Watch", "Clock", "Others"];
export const OTHERS_TYPE = "Others";

export const MAX_TYPE_LENGTH = 100;
export const MAX_BRAND_LENGTH = 100;
export const MAX_MODEL_LENGTH = 200;
export const MAX_QUANTITY = 500;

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
  if (value === null || value === undefined || String(value).trim() === "") {
    return `${label} is required.`;
  }
  const number = Number(value);
  if (!Number.isFinite(number) || number < 0) {
    return "Enter a price of 0 or more.";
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

  const brand = form.brand.trim();
  if (!brand) {
    errors.brand = "Brand is required.";
  } else if (brand.length > MAX_BRAND_LENGTH) {
    errors.brand = `Brand must be ${MAX_BRAND_LENGTH} characters or fewer.`;
  }

  const model = form.model.trim();
  if (!model) {
    errors.model = "Model is required.";
  } else if (model.length > MAX_MODEL_LENGTH) {
    errors.model = `Model must be ${MAX_MODEL_LENGTH} characters or fewer.`;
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
