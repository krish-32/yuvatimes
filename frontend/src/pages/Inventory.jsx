import { useState, useCallback, useEffect } from "react";
import { useNavigate } from "react-router-dom";
import { useQueryClient } from "@tanstack/react-query";
import {
  Package,
  Plus,
  Printer,
  Check,
  RefreshCw,
  Loader2,
  AlertCircle,
  Tag,
  Pencil,
  Trash2,
  Search,
  X,
  AlertTriangle,
  Eye,
  Share2,
} from "lucide-react";
import GlassCard from "../components/GlassCard";
import GlassInput from "../components/GlassInput";
import GlassSelect from "../components/GlassSelect";
import GlassButton from "../components/GlassButton";
import GlassModal from "../components/GlassModal";
import ErrorDisplay, { getErrorType } from "../components/ErrorDisplay";
import {
  useProducts,
  useDraftBatches,
  useGenerateBatch,
  usePrintZpl,
  useCommitBatch,
  useRevertBatch,
  useUpdateProduct,
  useDeleteProduct,
} from "../hooks/useInventoryAPI";
import { useBrowserPrint } from "../hooks/useBrowserPrint";
import { useToastStore } from "../store/useToastStore";
import { inventoryKeys } from "../lib/queryClient";
import { zplToPdfBlob, sharePdf, canShareFiles } from "../utils/zplPdf";
import {
  PRODUCT_TYPES,
  OTHERS_TYPE,
  getLabelSizeForType,
  getBrandModelLimits,
  splitProductType,
  joinProductType,
  validateProductForm,
} from "../utils/productForm";

const EMPTY_BATCH_FORM = {
  productType: "Watch",
  customCategory: "",
  brand: "",
  model: "",
  purchasePrice: "",
  sellingPrice: "",
  quantity: 1,
};

export default function Inventory() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  /* ── Existing query hooks ──────────────────────────────────── */
  const [searchInput, setSearchInput] = useState("");
  const [appliedSearch, setAppliedSearch] = useState("");

  const {
    data: products = [],
    isLoading: loadingProducts,
    error: productsError,
    refetch: refetchProducts,
  } = useProducts(appliedSearch);
  const {
    data: batches = [],
    isLoading: loadingBatches,
    error: batchesError,
    refetch: refetchBatches,
  } = useDraftBatches();

  const { mutateAsync: generateBatch, isPending: isGenerating } =
    useGenerateBatch();
  const { mutateAsync: printZpl, isPending: isPrinting } = usePrintZpl();
  const { mutateAsync: commitBatch, isPending: isCommitting } =
    useCommitBatch();
  const { mutateAsync: revertBatch, isPending: isReverting } = useRevertBatch();
  const { printerError, printZpl: printZplToDevice } = useBrowserPrint();

  const [showBatchForm, setShowBatchForm] = useState(false);
  const [activeWorkflowBatch, setActiveWorkflowBatch] = useState(null);
  const [workflowStep, setWorkflowStep] = useState(0);
  const [actionBatchId, setActionBatchId] = useState(null);

  // Barcode preview & share state
  const [previewUrl, setPreviewUrl] = useState(null);
  const [previewLoading, setPreviewLoading] = useState(false);
  const [sharing, setSharing] = useState(false);
  const [shareSupported] = useState(() => canShareFiles());

  // Revoke the preview object URL when the Step 1 modal is closed.
  useEffect(() => {
    if (workflowStep !== 1 && previewUrl) {
      URL.revokeObjectURL(previewUrl);
      setPreviewUrl(null);
    }
  }, [workflowStep, previewUrl]);

  // Clear the previous preview whenever the active batch (and its label size) changes.
  useEffect(() => {
    if (previewUrl) {
      URL.revokeObjectURL(previewUrl);
      setPreviewUrl(null);
    }
  }, [activeWorkflowBatch]);

  const { mutateAsync: updateProduct, isPending: isUpdatingProduct } =
    useUpdateProduct();
  const [editingProduct, setEditingProduct] = useState(null);
  const [editForm, setEditForm] = useState(null);
  const [editErrors, setEditErrors] = useState({});
  const [editError, setEditError] = useState(null);

  /* ── Delete state ──────────────────────────────────────────── */
  const { mutateAsync: deleteProduct, isPending: isDeleting } =
    useDeleteProduct();
  const [deletingProduct, setDeletingProduct] = useState(null);

  /* ── Toast state ───────────────────────────────────────────── */
  const addToast = useToastStore((state) => state.addToast);

  /* ── Search handlers (button-triggered only) ────────────────── */
  const handleApplySearch = useCallback(() => {
    setAppliedSearch(searchInput.trim());
  }, [searchInput]);

  const handleClearSearch = useCallback(() => {
    setSearchInput("");
    setAppliedSearch("");
  }, []);

  const hasActiveSearch = appliedSearch.length > 0;

  /* ── Edit helpers ──────────────────────────────────────────── */
  const openEditModal = (product) => {
    setEditingProduct(product);
    setEditForm({
      ...splitProductType(product.productType || ""),
      brand: product.brand || "",
      model: product.model || "",
      purchasePrice: product.purchasePrice ?? "",
      sellingPrice: product.sellingPrice ?? "",
    });
    setEditErrors({});
    setEditError(null);
  };

  const closeEditModal = () => {
    setEditingProduct(null);
    setEditErrors({});
    setEditError(null);
  };

  const updateEditField = (name, value) => {
    setEditForm((prev) => ({ ...prev, [name]: value }));
    setEditErrors((prev) => ({ ...prev, [name]: undefined }));
  };

  const handleUpdateProduct = async () => {
    if (!editingProduct?.id) return;
    const errors = validateProductForm(editForm);
    setEditErrors(errors);
    setEditError(null);
    if (Object.keys(errors).length > 0) return;
    try {
      await updateProduct({
        id: editingProduct.id,
        payload: {
          productType: joinProductType(editForm),
          brand: editForm.brand.trim(),
          model: editForm.model.trim(),
          purchasePrice: Number.parseFloat(editForm.purchasePrice) || 0,
          sellingPrice: Number.parseFloat(editForm.sellingPrice) || 0,
        },
      });
      closeEditModal();
      addToast("success", "Product updated successfully");
    } catch (err) {
      setEditError(err.message);
    }
  };

  /* ── Delete helpers ────────────────────────────────────────── */
  const openDeleteModal = (product) => {
    setDeletingProduct(product);
  };

  const handleDeleteProduct = async () => {
    if (!deletingProduct?.id) return;
    const queryKey = inventoryKeys.products(appliedSearch);

    // Cancel any in-flight refetches so they don't clobber the optimistic state
    await queryClient.cancelQueries({ queryKey });
    const previousProducts = queryClient.getQueryData(queryKey) || [];

    // ── Optimistic Update: remove the product row immediately ──
    queryClient.setQueryData(queryKey, (old = []) =>
      old.filter((p) => p.id !== deletingProduct.id),
    );
    setDeletingProduct(null);

    try {
      const result = await deleteProduct(deletingProduct.id);
      const barcodesRemoved =
        result?.data?.barcodesRemoved ?? result?.barcodesRemoved ?? 0;
      addToast("success", `Product and ${barcodesRemoved} barcode(s) deleted.`);
    } catch (err) {
      // ── Rollback: restore the previous product list ──
      queryClient.setQueryData(queryKey, previousProducts);
      addToast("error", err.message);
    }
  };

  /* ── Batch form ────────────────────────────────────────────── */
  const [batchForm, setBatchForm] = useState(EMPTY_BATCH_FORM);
  const [batchErrors, setBatchErrors] = useState({});
  const [batchError, setBatchError] = useState(null);
  const [formError, setFormError] = useState(null);
  const [discardingBatch, setDiscardingBatch] = useState(null);

  const closeBatchForm = () => {
    setShowBatchForm(false);
    setBatchForm(EMPTY_BATCH_FORM);
    setBatchErrors({});
    setBatchError(null);
  };

  const updateBatchField = (name, value) => {
    setBatchForm((prev) => ({ ...prev, [name]: value }));
    setBatchErrors((prev) => ({ ...prev, [name]: undefined }));
  };

  const handleRefresh = async () => {
    await Promise.all([refetchProducts(), refetchBatches()]);
  };

  const handleGenerateBatch = async (e) => {
    e.preventDefault();
    const errors = validateProductForm(batchForm, { withQuantity: true });
    setBatchErrors(errors);
    setBatchError(null);
    if (Object.keys(errors).length > 0) return;
    try {
      const payload = {
        productType: joinProductType(batchForm),
        brand: batchForm.brand.trim(),
        model: batchForm.model.trim(),
        purchasePrice: Number.parseFloat(batchForm.purchasePrice) || 0,
        sellingPrice: Number.parseFloat(batchForm.sellingPrice) || 0,
        quantity: parseInt(batchForm.quantity, 10),
      };
      const response = await generateBatch(payload);
      const data = response.data || response;

      const rawSerials = data.serials || data.barcodes || [];
      const serialList = rawSerials.map((b) =>
        typeof b === "string" ? b : b.serial || b.barcodeValue,
      );

      const batch = {
        batchId: data.batch_id || data.batchId || data.id,
        serials: serialList,
        ...payload,
        status: "DRAFT",
      };

      // Auto-trigger the 2-step workflow immediately
      setActiveWorkflowBatch(batch);
      setWorkflowStep(1);

      closeBatchForm();

      // UI instantly refreshes because useGenerateBatch invalidates the draftBatches query!
    } catch (err) {
      setBatchError(err.message);
    }
  };

  // Label size follows the batch's product type (Clock 48x48mm, others 48x24mm).
  // Labelary expects the size in inches; use whole-inch values (e.g. "2x1",
  // "2x2") to avoid API failures with decimal sizes. For 48x24mm with 2+ serials,
  // stickers are printed two per page side by side (96x24mm -> "4x1").
  const getLabelSize = useCallback(() => {
    const { widthMM, heightMM } = getLabelSizeForType(
      activeWorkflowBatch?.productType,
    );

    const serialCount = activeWorkflowBatch?.serials?.length || 1;
    const sideBySide = heightMM === 24 && serialCount >= 2;
    const renderWidthMM = sideBySide ? widthMM * 2 : widthMM;

    const labelarySize = `${Math.round(renderWidthMM / 25.4)}x${Math.round(heightMM / 25.4)}`;
    return {
      widthMM,
      heightMM,
      sizeStr: `${widthMM}x${heightMM}`,
      labelarySize,
    };
  }, [activeWorkflowBatch]);

  // Fetch the ZPL code for the active workflow batch from the backend.
  const getBatchZpl = useCallback(async () => {
    if (!activeWorkflowBatch) return null;
    const payload = {
      brand: activeWorkflowBatch.brand,
      model: activeWorkflowBatch.model,
      price: activeWorkflowBatch.sellingPrice
        ? activeWorkflowBatch.sellingPrice.toString()
        : "0",
      serials: activeWorkflowBatch.serials,
      size: getLabelSize().sizeStr,
    };
    const response = await printZpl(payload);
    return response.data?.zpl || response.zpl || response;
  }, [activeWorkflowBatch, printZpl, getLabelSize]);

  // Generate a PDF preview of the barcodes and show it in the modal.
  const handlePreview = useCallback(async () => {
    if (!activeWorkflowBatch) return;
    setFormError(null);
    setPreviewLoading(true);
    try {
      const zplData = await getBatchZpl();
      const blob = await zplToPdfBlob(zplData, getLabelSize().labelarySize);
      if (previewUrl) URL.revokeObjectURL(previewUrl);
      setPreviewUrl(URL.createObjectURL(blob));
    } catch (err) {
      setFormError(err.message || printerError);
    } finally {
      setPreviewLoading(false);
    }
  }, [
    activeWorkflowBatch,
    getBatchZpl,
    getLabelSize,
    previewUrl,
    printerError,
  ]);

  // Share the barcode PDF to third-party apps on the device.
  const handleShare = useCallback(async () => {
    if (!activeWorkflowBatch) return;
    setFormError(null);
    setSharing(true);
    try {
      const zplData = await getBatchZpl();
      const blob = await zplToPdfBlob(zplData, getLabelSize().labelarySize);
      const filename = `barcodes-${activeWorkflowBatch.brand}-${activeWorkflowBatch.model}.pdf`;
      await sharePdf(blob, filename);
      addToast("success", "Barcode PDF shared");
    } catch (err) {
      if (err?.name !== "AbortError") {
        // Only treat real failures as errors; a dismissed share sheet is fine.
        setFormError(err.message || printerError);
        return;
      }
    } finally {
      setSharing(false);
    }
    // After sharing (or dismissing the share sheet), show the in-stock
    // confirmation instead of the preview UI.
    setWorkflowStep(2);
  }, [activeWorkflowBatch, getBatchZpl, getLabelSize, printerError, addToast]);

  const handleSilentPrint = async () => {
    if (!activeWorkflowBatch) return;
    setFormError(null);
    try {
      // 1. Get the ZPL code from the backend
      const zplData = await getBatchZpl();

      // 2. Convert ZPL to Image via Labelary and trigger window.print()
      await printZplToDevice(zplData, getLabelSize().labelarySize);

      // Automatically transition to step 2 after successful print dispatch
      setWorkflowStep(2);
    } catch (err) {
      setFormError(err.message || printerError);
    }
  };

  const handleConfirmStock = async (confirm) => {
    if (!activeWorkflowBatch) return;
    if (confirm) {
      try {
        await commitBatch(activeWorkflowBatch.batchId);
        // UI instantly refreshes because useCommitBatch invalidates queries!
      } catch (err) {
        setFormError(err.message);
        return;
      }
    }
    // Close the workflow modal
    setActiveWorkflowBatch(null);
    setWorkflowStep(0);
  };

  const handleRevert = async (batch) => {
    setActionBatchId(batch.batchId);
    try {
      await revertBatch(batch.batchId);
      // UI instantly refreshes because useRevertBatch invalidates queries!
    } catch (err) {
      setFormError(err.message);
    } finally {
      setActionBatchId(null);
    }
  };

  const handleConfirmDiscard = async () => {
    if (!discardingBatch) return;
    await handleRevert(discardingBatch);
    setDiscardingBatch(null);
  };

  /* ── Catalog table body (avoids nested ternary – SonarQube S3358) ── */
  let catalogContent;
  if (loadingProducts) {
    catalogContent = (
      <tr>
        <td colSpan="8" className="px-6 py-8 text-center">
          <Loader2
            className="animate-spin text-primary-500 mx-auto mb-2"
            size={24}
          />
          <p className="text-sm text-primary-700/60">Loading catalog...</p>
        </td>
      </tr>
    );
  } else if (products.length === 0) {
    catalogContent = (
      <tr>
        <td colSpan={8} className="text-center py-12 text-primary-700/50">
          {hasActiveSearch
            ? "No products match your search criteria."
            : "No products found. Generate a batch to get started."}
        </td>
      </tr>
    );
  } else {
    catalogContent = products.map((p, i) => (
      <tr
        key={p.id || i}
        className="border-b border-white/20 hover:bg-white/20 transition-colors"
      >
        <td className="px-6 py-3 text-sm text-primary-800">
          {p.productType || p.type || "—"}
        </td>
        <td className="px-6 py-3 text-sm font-medium text-primary-800">
          {p.brand || "—"}
        </td>
        <td className="px-6 py-3 text-sm text-primary-700">{p.model || "—"}</td>
        <td className="px-6 py-3 text-sm text-right text-primary-700">
          ₹{(p.purchasePrice || 0).toFixed(2)}
        </td>
        <td className="px-6 py-3 text-sm text-right font-semibold text-primary-800">
          ₹{(p.sellingPrice || 0).toFixed(2)}
        </td>
        <td className="px-6 py-3 text-sm text-center text-primary-700">
          {p.totalUnits || 0}
        </td>
        <td className="px-6 py-3 text-sm text-center">
          <span
            className={`inline-block px-2.5 py-0.5 rounded-full text-xs font-medium
              ${
                (p.availableUnits || 0) <= 5
                  ? "bg-secondary-500/20 text-secondary-700"
                  : "bg-green-500/20 text-green-700"
              }`}
          >
            {p.availableUnits || 0}
          </span>
        </td>
        <td className="px-6 py-3 text-sm text-center">
          <div className="flex items-center justify-center gap-1">
            {p.id && (
              <button
                onClick={() => navigate(`/inventory/products/${p.id}`)}
                className="p-1.5 text-emerald-500 hover:text-emerald-700 hover:bg-emerald-500/10 rounded-lg transition-colors"
                title="View Product Items"
                aria-label={`View items for ${p.brand} ${p.model}`}
              >
                <Eye size={16} />
              </button>
            )}
            <button
              onClick={() => openEditModal(p)}
              className="p-1.5 text-primary-500 hover:text-primary-700 hover:bg-primary-500/10 rounded-lg transition-colors"
              title="Edit Product"
              aria-label={`Edit ${p.brand} ${p.model}`}
            >
              <Pencil size={16} />
            </button>
            <button
              onClick={() => openDeleteModal(p)}
              className="p-1.5 text-red-400 hover:text-red-600 hover:bg-red-500/10 rounded-lg transition-colors"
              title="Delete Product"
              aria-label={`Delete ${p.brand} ${p.model}`}
            >
              <Trash2 size={16} />
            </button>
          </div>
        </td>
      </tr>
    ));
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h1 className="font-display text-2xl lg:text-3xl font-bold text-primary-800">
            Product Inventory
          </h1>
          <p className="text-primary-700/60 mt-1">
            View catalog, generate barcode batches, and manage stock
          </p>
        </div>
        <div className="flex gap-3">
          <GlassButton
            variant="secondary"
            onClick={handleRefresh}
            isLoading={loadingProducts || loadingBatches}
          >
            <RefreshCw size={16} />
            Refresh
          </GlassButton>
          <GlassButton onClick={() => setShowBatchForm(true)}>
            <Plus size={16} />
            Add Products
          </GlassButton>
        </div>
      </div>

      {/* API error — full styled display */}
      {(productsError || batchesError) && !formError && (
        <ErrorDisplay
          status={getErrorType(productsError || batchesError)}
          errorMessage={(productsError || batchesError)?.message}
          onRetry={handleRefresh}
          showHomeButton={false}
          showBackButton={false}
        />
      )}

      {/* Form validation error — inline banner */}
      {formError && (
        <GlassCard className="!bg-secondary-500/20 !border-secondary-400/50">
          <div className="flex items-start gap-3">
            <AlertCircle className="text-secondary-600 mt-0.5" size={20} />
            <div>
              <h3 className="font-semibold text-secondary-800">
                Validation Error
              </h3>
              <p className="text-sm text-secondary-700">{formError}</p>
            </div>
          </div>
        </GlassCard>
      )}

      {/* ── Search / Filter Bar ──────────────────────────────── */}
      <GlassCard className="!py-3 !px-5">
        <div className="search-bar-container flex items-center gap-3">
          <Search
            size={18}
            className="text-primary-600 shrink-0 hidden sm:block"
          />
          <input
            type="text"
            placeholder="Search by product type, brand, or model…"
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && handleApplySearch()}
            maxLength={100}
            className="glass-input flex-1 px-4 py-2 text-sm text-primary-900 bg-white/40 min-w-0"
            id="inventory-search-input"
          />
          <div className="search-bar-actions flex gap-2 shrink-0">
            <GlassButton onClick={handleApplySearch} className="!py-2 !px-4">
              <Search size={14} />
              <span className="hidden sm:inline">Search</span>
            </GlassButton>
            {hasActiveSearch && (
              <GlassButton
                variant="secondary"
                onClick={handleClearSearch}
                className="!py-2 !px-4"
              >
                <X size={14} />
                <span className="hidden sm:inline">Clear</span>
              </GlassButton>
            )}
          </div>
        </div>
        {hasActiveSearch && (
          <div className="mt-2 flex items-center gap-2 text-xs text-primary-700/70 flex-wrap">
            <span>Searching for:</span>
            <span className="px-2 py-0.5 rounded-full bg-primary-500/10 text-primary-700 font-medium">
              &ldquo;{appliedSearch}&rdquo;
            </span>
            <span className="text-primary-600/50">
              across type, brand &amp; model
            </span>
          </div>
        )}
      </GlassCard>

      {/* Product catalog table */}
      <GlassCard className="!p-0 overflow-hidden">
        <div className="flex items-center gap-2 px-6 py-4 border-b border-white/30">
          <Package className="text-primary-600" size={20} />
          <h2 className="font-display text-lg font-semibold text-primary-800">
            Product Catalog
          </h2>
          {hasActiveSearch && (
            <span className="ml-2 text-xs text-primary-600/70">
              ({products.length} result{products.length !== 1 ? "s" : ""})
            </span>
          )}
        </div>
        <div className="overflow-x-auto">
          <table className="w-full">
            <thead>
              <tr className="border-b border-white/30">
                <th className="text-left text-xs font-semibold text-primary-700/60 uppercase tracking-wide px-6 py-3">
                  Type
                </th>
                <th className="text-left text-xs font-semibold text-primary-700/60 uppercase tracking-wide px-6 py-3">
                  Brand
                </th>
                <th className="text-left text-xs font-semibold text-primary-700/60 uppercase tracking-wide px-6 py-3">
                  Model
                </th>
                <th className="text-right text-xs font-semibold text-primary-700/60 uppercase tracking-wide px-6 py-3">
                  Purchase
                </th>
                <th className="text-right text-xs font-semibold text-primary-700/60 uppercase tracking-wide px-6 py-3">
                  Selling
                </th>
                <th className="text-center text-xs font-semibold text-primary-700/60 uppercase tracking-wide px-6 py-3">
                  Total
                </th>
                <th className="text-center text-xs font-semibold text-primary-700/60 uppercase tracking-wide px-6 py-3">
                  Available
                </th>
                <th className="text-center text-xs font-semibold text-primary-700/60 uppercase tracking-wide px-6 py-3">
                  Actions
                </th>
              </tr>
            </thead>
            <tbody>{catalogContent}</tbody>
          </table>
        </div>
      </GlassCard>

      {/* Batch staging area */}
      {batches.length > 0 && (
        <div className="space-y-4">
          <h2 className="font-display text-lg font-semibold text-primary-800 flex items-center gap-2">
            <Tag className="text-primary-600" size={20} />
            Batch Staging Area (Drafts)
          </h2>
          {batches.map((batch) => (
            <GlassCard key={batch.batchId}>
              <div className="flex flex-col lg:flex-row lg:items-center justify-between gap-4">
                <div className="flex-1">
                  <div className="flex items-center gap-3 flex-wrap">
                    <span className="font-display font-semibold text-primary-800">
                      {batch.brand} {batch.model}
                    </span>
                    <span
                      className={`px-2.5 py-0.5 rounded-full text-xs font-medium
                        ${
                          batch.status === "IN_STOCK"
                            ? "bg-green-500/20 text-green-700"
                            : "bg-accent-200/40 text-primary-700"
                        }`}
                    >
                      {batch.status}
                    </span>
                    <span className="text-sm text-primary-700/60">
                      {batch.serials.length} barcodes
                    </span>
                  </div>
                  {/* CSS-only display limit: nth-child hides <span>s beyond 8; <small> stays visible */}
                  <div className="flex flex-wrap gap-2 mt-3 [&>span:nth-child(n+9)]:hidden">
                    {batch.serials.map((s) => (
                      <span
                        key={`${batch.batchId}-${s}`}
                        className="px-2 py-1 rounded-lg bg-white/40 text-xs font-mono text-primary-800 border border-white/50"
                      >
                        {s}
                      </span>
                    ))}
                    {batch.serials.length > 8 && (
                      <small className="px-2 py-1 text-xs text-primary-700/60">
                        +{batch.serials.length - 8} more
                      </small>
                    )}
                  </div>
                </div>
                {batch.status === "DRAFT" && (
                  <div className="flex items-center gap-2">
                    <GlassButton
                      variant="danger"
                      onClick={() => setDiscardingBatch(batch)}
                      isLoading={isReverting && actionBatchId === batch.batchId}
                    >
                      Discard
                    </GlassButton>
                    <GlassButton
                      onClick={() => {
                        setActiveWorkflowBatch(batch);
                        setWorkflowStep(1);
                      }}
                      isLoading={isPrinting || isCommitting}
                    >
                      Print & Receive
                    </GlassButton>
                  </div>
                )}
                {batch.status === "IN_STOCK" && (
                  <div className="flex items-center gap-2 text-green-600 font-medium text-sm">
                    <Check size={18} />
                    Committed to stock
                  </div>
                )}
              </div>
            </GlassCard>
          ))}
        </div>
      )}

      {/* Step 1: Draft Review & Print Modal */}
      <GlassModal
        open={workflowStep === 1 && !!activeWorkflowBatch}
        onClose={() => setWorkflowStep(0)}
        title="Step 1: Print Barcode"
        footer={
          <>
            <GlassButton variant="secondary" onClick={() => setWorkflowStep(0)}>
              Cancel
            </GlassButton>
            {shareSupported && (
              <GlassButton
                variant="secondary"
                onClick={handleShare}
                isLoading={sharing}
              >
                <Share2 size={16} />
                Share
              </GlassButton>
            )}
            <GlassButton onClick={handleSilentPrint} isLoading={isPrinting}>
              <Printer size={16} />
              Print Barcode
            </GlassButton>
          </>
        }
      >
        <div className="space-y-4 text-primary-800">
          <p className="text-sm">
            Please review the details for this draft batch before printing.
          </p>
          <div className="glass-card p-4 space-y-2">
            <div className="flex justify-between border-b border-white/20 pb-2">
              <span className="font-semibold">Brand / Model</span>
              <span>
                {activeWorkflowBatch?.brand} {activeWorkflowBatch?.model}
              </span>
            </div>
            <div className="flex justify-between border-b border-white/20 pb-2">
              <span className="font-semibold">Selling Price</span>
              <span>₹{activeWorkflowBatch?.sellingPrice}</span>
            </div>
            <div className="flex justify-between border-b border-white/20 pb-2">
              <span className="font-semibold">Labels to Print</span>
              <span>{activeWorkflowBatch?.serials?.length || 0}</span>
            </div>
            <div className="flex justify-between">
              <span className="font-semibold">Label Size</span>
              <span>
                {getLabelSize().widthMM}×{getLabelSize().heightMM}mm
              </span>
            </div>
          </div>

          {/* Barcode preview */}
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <span className="text-sm font-semibold">Barcode Preview</span>
              <GlassButton
                variant="secondary"
                onClick={handlePreview}
                isLoading={previewLoading}
                className="!py-1.5 !px-3 !text-xs"
              >
                <Eye size={14} />
                {previewUrl ? "Refresh Preview" : "Generate Preview"}
              </GlassButton>
            </div>
            {previewUrl ? (
              <iframe
                src={previewUrl}
                title="Barcode Preview"
                className="w-full h-64 rounded-xl border border-white/30 bg-white"
              />
            ) : (
              <div className="flex items-center justify-center h-40 rounded-xl border border-dashed border-white/40 text-sm text-primary-700/50">
                Click &ldquo;Generate Preview&rdquo; to see the barcode labels.
              </div>
            )}
          </div>
        </div>
      </GlassModal>

      {/* Step 2: Quality & Stock Confirmation Modal */}
      <GlassModal
        open={workflowStep === 2 && !!activeWorkflowBatch}
        onClose={() => handleConfirmStock(false)}
        title="Step 2: Confirm Quality & Stock"
        footer={
          <>
            <GlassButton variant="secondary" onClick={() => setWorkflowStep(1)}>
              ← Back
            </GlassButton>
            <GlassButton
              variant="secondary"
              onClick={() => handleConfirmStock(false)}
            >
              Close / Cancel
            </GlassButton>
            <GlassButton
              onClick={() => handleConfirmStock(true)}
              isLoading={isCommitting}
            >
              <Check size={16} />
              In-Stock
            </GlassButton>
          </>
        }
      >
        <div className="space-y-4 text-primary-800">
          <p className="text-sm">
            Did the barcode print correctly and clearly on the physical label?
          </p>
          <div className="glass-card p-4 space-y-2 text-sm bg-accent-200/20">
            <p>
              If you click <strong>In-Stock</strong>, the product status will be
              updated from Draft to In-Stock, and the items will become active
              in your inventory.
            </p>
            <p className="mt-2">
              If you click <strong>Close / Cancel</strong>, the batch will
              remain as a Draft so you can try printing again later.
            </p>
          </div>
        </div>
      </GlassModal>

      {/* Generate Batch Modal */}
      <GlassModal
        open={showBatchForm}
        onClose={closeBatchForm}
        title="Generate Barcode Batch"
        footer={
          <>
            <GlassButton variant="secondary" onClick={closeBatchForm}>
              Cancel
            </GlassButton>
            <GlassButton onClick={handleGenerateBatch} isLoading={isGenerating}>
              <Plus size={16} />
              Generate
            </GlassButton>
          </>
        }
      >
        <form onSubmit={handleGenerateBatch} className="space-y-4">
          {batchError && (
            <div className="flex items-start gap-3 p-3 rounded-xl bg-secondary-500/20 border border-secondary-400/50">
              <AlertCircle
                className="text-secondary-600 mt-0.5 shrink-0"
                size={18}
              />
              <p className="text-sm text-secondary-700">{batchError}</p>
            </div>
          )}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <GlassSelect
              label="Product Type"
              value={batchForm.productType}
              onChange={(e) => updateBatchField("productType", e.target.value)}
              error={batchErrors.productType}
            >
              {PRODUCT_TYPES.map((type) => (
                <option key={type} value={type}>
                  {type}
                </option>
              ))}
            </GlassSelect>
            {batchForm.productType === OTHERS_TYPE && (
              <GlassInput
                label="Category"
                value={batchForm.customCategory}
                onChange={(e) =>
                  updateBatchField("customCategory", e.target.value)
                }
                placeholder="e.g. Strap"
                error={batchErrors.customCategory}
              />
            )}
            <GlassInput
              label="Quantity"
              type="number"
              min="1"
              value={batchForm.quantity}
              onChange={(e) => updateBatchField("quantity", e.target.value)}
              error={batchErrors.quantity}
            />
            <GlassInput
              label="Brand"
              value={batchForm.brand}
              onChange={(e) => updateBatchField("brand", e.target.value)}
              placeholder="e.g. Rolex"
              maxLength={getBrandModelLimits(batchForm.productType).brand}
              error={batchErrors.brand}
            />
            <GlassInput
              label="Model"
              value={batchForm.model}
              onChange={(e) => updateBatchField("model", e.target.value)}
              placeholder="e.g. Submariner"
              maxLength={getBrandModelLimits(batchForm.productType).model}
              error={batchErrors.model}
            />
            <GlassInput
              label="Purchase Price (₹)"
              type="number"
              step="0.01"
              min="0"
              value={batchForm.purchasePrice}
              onChange={(e) =>
                updateBatchField("purchasePrice", e.target.value)
              }
              placeholder="0.00"
              error={batchErrors.purchasePrice}
            />
            <GlassInput
              label="Selling Price (₹)"
              type="number"
              step="0.01"
              min="0"
              value={batchForm.sellingPrice}
              onChange={(e) => updateBatchField("sellingPrice", e.target.value)}
              placeholder="0.00"
              error={batchErrors.sellingPrice}
            />
          </div>
          <p className="text-xs text-primary-700/50">
            This will generate {batchForm.quantity} unique 8-character DRAFT
            UUIDs for barcode labels.
          </p>
        </form>
      </GlassModal>

      {/* Edit Product Modal */}
      <GlassModal
        open={!!editingProduct}
        onClose={closeEditModal}
        title="Edit Product"
        footer={
          <>
            <GlassButton
              variant="secondary"
              onClick={closeEditModal}
              disabled={isUpdatingProduct}
            >
              Cancel
            </GlassButton>
            <GlassButton
              onClick={handleUpdateProduct}
              isLoading={isUpdatingProduct}
            >
              Save Changes
            </GlassButton>
          </>
        }
      >
        {editForm && (
          <div className="space-y-4 pt-2">
            {editError && (
              <div className="flex items-start gap-3 p-3 rounded-xl bg-secondary-500/20 border border-secondary-400/50">
                <AlertCircle
                  className="text-secondary-600 mt-0.5 shrink-0"
                  size={18}
                />
                <p className="text-sm text-secondary-700">{editError}</p>
              </div>
            )}
            <GlassSelect
              label="Product Type"
              value={editForm.productType}
              onChange={(e) => updateEditField("productType", e.target.value)}
              error={editErrors.productType}
            >
              {!editForm.productType && (
                <option value="" disabled>
                  Select a type
                </option>
              )}
              {PRODUCT_TYPES.map((type) => (
                <option key={type} value={type}>
                  {type}
                </option>
              ))}
            </GlassSelect>
            {editForm.productType === OTHERS_TYPE && (
              <GlassInput
                label="Category"
                value={editForm.customCategory}
                onChange={(e) =>
                  updateEditField("customCategory", e.target.value)
                }
                placeholder="e.g. Strap"
                error={editErrors.customCategory}
              />
            )}
            <GlassInput
              label="Brand"
              value={editForm.brand}
              onChange={(e) => updateEditField("brand", e.target.value)}
              placeholder="e.g. Rolex"
              maxLength={getBrandModelLimits(editForm.productType).brand}
              error={editErrors.brand}
            />
            <GlassInput
              label="Model"
              value={editForm.model}
              onChange={(e) => updateEditField("model", e.target.value)}
              placeholder="e.g. Submariner"
              maxLength={getBrandModelLimits(editForm.productType).model}
              error={editErrors.model}
            />
            <div className="grid grid-cols-2 gap-4">
              <GlassInput
                label="Purchase Price (₹)"
                type="number"
                step="0.01"
                min="0"
                value={editForm.purchasePrice}
                onChange={(e) =>
                  updateEditField("purchasePrice", e.target.value)
                }
                placeholder="0.00"
                error={editErrors.purchasePrice}
              />
              <GlassInput
                label="Selling Price (₹)"
                type="number"
                step="0.01"
                min="0"
                value={editForm.sellingPrice}
                onChange={(e) =>
                  updateEditField("sellingPrice", e.target.value)
                }
                placeholder="0.00"
                error={editErrors.sellingPrice}
              />
            </div>
          </div>
        )}
      </GlassModal>

      {/* ── Discard Confirmation Modal ───────────────────────── */}
      <GlassModal
        open={!!discardingBatch}
        onClose={() => setDiscardingBatch(null)}
        title="Discard Item?"
        footer={
          <>
            <GlassButton
              variant="secondary"
              onClick={() => setDiscardingBatch(null)}
              disabled={isReverting}
            >
              Cancel
            </GlassButton>
            <GlassButton
              variant="danger"
              onClick={handleConfirmDiscard}
              isLoading={isReverting}
            >
              <Trash2 size={16} />
              Discard
            </GlassButton>
          </>
        }
      >
        {discardingBatch && (
          <div className="space-y-4 text-sm text-primary-800">
            <p>
              The draft batch for{" "}
              <strong>
                {discardingBatch.brand} {discardingBatch.model}
              </strong>{" "}
              with {discardingBatch.serials.length} barcode(s) will be removed.
              This cannot be undone.
            </p>
          </div>
        )}
      </GlassModal>

      {/* ── Delete Confirmation Modal ────────────────────────── */}
      <GlassModal
        open={!!deletingProduct}
        onClose={() => setDeletingProduct(null)}
        title="Delete Product?"
        footer={
          <>
            <GlassButton
              variant="secondary"
              onClick={() => setDeletingProduct(null)}
              disabled={isDeleting}
            >
              Cancel
            </GlassButton>
            <GlassButton
              variant="danger"
              onClick={handleDeleteProduct}
              isLoading={isDeleting}
            >
              <Trash2 size={16} />
              Confirm Delete
            </GlassButton>
          </>
        }
      >
        {deletingProduct && (
          <div className="space-y-4">
            <div className="flex items-start gap-3 p-4 rounded-xl bg-red-50/60 border border-red-200/60">
              <AlertTriangle
                className="text-red-500 mt-0.5 shrink-0"
                size={20}
              />
              <div className="text-sm text-red-800">
                <p className="font-semibold mb-1">
                  This action is irreversible!
                </p>
                <p>
                  Deleting this product will <strong>permanently remove</strong>{" "}
                  the product record and{" "}
                  <strong>all associated barcodes</strong> (including DRAFT,
                  IN_STOCK, STAGED, and SOLD entries).
                </p>
              </div>
            </div>
            <div className="glass-card p-4 space-y-2 text-sm">
              <div className="flex justify-between border-b border-white/20 pb-2">
                <span className="font-semibold text-primary-800">Product</span>
                <span className="text-primary-700">
                  {deletingProduct.brand} {deletingProduct.model}
                </span>
              </div>
              <div className="flex justify-between border-b border-white/20 pb-2">
                <span className="font-semibold text-primary-800">Type</span>
                <span className="text-primary-700">
                  {deletingProduct.productType || "—"}
                </span>
              </div>
              <div className="flex justify-between border-b border-white/20 pb-2">
                <span className="font-semibold text-primary-800">
                  Total Barcodes
                </span>
                <span className="text-primary-700">
                  {deletingProduct.totalUnits || 0}
                </span>
              </div>
              <div className="flex justify-between">
                <span className="font-semibold text-primary-800">
                  Available Stock
                </span>
                <span className="text-primary-700">
                  {deletingProduct.availableUnits || 0}
                </span>
              </div>
            </div>
          </div>
        )}
      </GlassModal>
    </div>
  );
}
