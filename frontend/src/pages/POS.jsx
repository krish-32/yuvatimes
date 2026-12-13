import { useState, useMemo } from "react";
import { CheckCircle2, Receipt, Printer, Share2, Loader2 } from "lucide-react";

import GlassCard from "../components/GlassCard";
import GlassButton from "../components/GlassButton";
import ErrorDisplay, { getErrorType } from "../components/ErrorDisplay";
import GlassModal from "../components/GlassModal";
import PosTabs from "../components/PosTabs";
import PosScanner from "../components/PosScanner";
import PosCartList from "../components/PosCartList";

import { useCheckoutSession } from "../hooks/useCheckoutSession";
import { usePosStore } from "../store/usePosStore";
import { useBrowserPrint } from "../hooks/useBrowserPrint";
import { generateReceiptZpl } from "../utils/receiptZpl";
import { zplToPdfBlob, sharePdf, canShareFiles } from "../utils/zplPdf";
import { roundToRupeePaise } from "../utils/helpers";

const DISCOUNT_TYPE_OPTIONS = [
  { type: "rupees", label: "₹" },
  { type: "percentage", label: "%" },
];

export default function POS() {
  const activeSessionId = usePosStore((state) => state.activeSessionId);
  const setDiscount = usePosStore((state) => state.setDiscount);
  const setDiscountType = usePosStore((state) => state.setDiscountType);

  const activeSession = usePosStore((state) =>
    state.sessions.find((s) => s.id === state.activeSessionId),
  );
  const discount = activeSession?.discount || 0;
  const discountType = activeSession?.discountType || "rupees";

  const {
    items,
    loading,
    error,
    completing,
    scanItem,
    removeItem,
    completeCheckout,
  } = useCheckoutSession(activeSessionId);

  const [showCompleteModal, setShowCompleteModal] = useState(false);

  // Bill preview & share state (similar to the barcode flow)
  const [billData, setBillData] = useState(null); // { zpl, size }
  const [billPreviewUrl, setBillPreviewUrl] = useState(null);
  const [billPreviewLoading, setBillPreviewLoading] = useState(false);
  const [sharingBill, setSharingBill] = useState(false);
  const [shareSupported] = useState(() => canShareFiles());

  const { isPrinting, printZpl } = useBrowserPrint();

  const handleRemove = async (serial) => {
    try {
      await removeItem(serial);
    } catch {
      // error is handled in useCheckoutSession and displayed below
    }
  };

  const handleComplete = async () => {
    try {
      const data = await completeCheckout(calculatedDiscountAmount);
      setShowCompleteModal(false);

      // Generate the A5 bill ZPL and show a preview with print/share options.
      const receiptData = {
        storeName: "YUVA TIMES",
        sessionId: data?.data?.invoiceNumber || activeSessionId,
        items,
        subtotal,
        discountAmount: calculatedDiscountAmount,
        roundOff,
        totalDue: total,
      };

      const { zpl, size } = generateReceiptZpl(receiptData);
      setBillData({ zpl, size });
      setBillPreviewLoading(true);
      try {
        const blob = await zplToPdfBlob(zpl, size);
        if (billPreviewUrl) URL.revokeObjectURL(billPreviewUrl);
        setBillPreviewUrl(URL.createObjectURL(blob));
      } catch (err) {
        console.error("Bill preview failed:", err);
      } finally {
        setBillPreviewLoading(false);
      }
    } catch {
      // error handled in useCheckoutSession
    }
  };

  const closeBillPreview = () => {
    if (billPreviewUrl) URL.revokeObjectURL(billPreviewUrl);
    setBillPreviewUrl(null);
    setBillData(null);
  };

  const handlePrintBill = async () => {
    if (!billData) return;
    try {
      await printZpl(billData.zpl, billData.size);
    } catch (err) {
      console.error("Bill print failed:", err);
    } finally {
      // Close the preview after the print dialog is dispatched.
      closeBillPreview();
    }
  };

  const handleShareBill = async () => {
    if (!billData) return;
    setSharingBill(true);
    try {
      const blob = await zplToPdfBlob(billData.zpl, billData.size);
      const filename = `bill-${billData.size.replace("x", "-")}.pdf`;
      await sharePdf(blob, filename);
    } catch (err) {
      if (err?.name !== "AbortError") {
        console.error("Bill share failed:", err);
      }
    } finally {
      setSharingBill(false);
    }
  };

  // Performance Optimization: Cache these calculations
  const { subtotal, total, roundOff, calculatedDiscountAmount } =
    useMemo(() => {
      const calculatedSubtotal = items.reduce(
        (sum, item) => sum + (item.sellingPrice || item.price || 0),
        0,
      );

      let discountAmt = 0;
      if (discountType === "percentage") {
        discountAmt = calculatedSubtotal * (discount / 100);
      } else {
        discountAmt = discount;
      }
      // Keep the discount within [0, subtotal]; the server rejects anything outside that range.
      discountAmt = Math.min(Math.max(discountAmt, 0), calculatedSubtotal);

      // Round the amount to pay to the nearest rupee, in paise, matching the server.
      const subtotalPaise = Math.round(calculatedSubtotal * 100);
      const discountPaise = Math.round(discountAmt * 100);
      const beforeRoundPaise = subtotalPaise - discountPaise;
      const payablePaise = roundToRupeePaise(beforeRoundPaise);

      return {
        subtotal: calculatedSubtotal,
        total: payablePaise / 100,
        roundOff: (payablePaise - beforeRoundPaise) / 100,
        calculatedDiscountAmount: discountAmt,
      };
    }, [items, discount, discountType]);

  if (!activeSessionId) {
    return (
      <div className="flex h-[50vh] items-center justify-center text-primary-700/50">
        No active sale. Open a sale to continue.
      </div>
    );
  }

  return (
    <div className="space-y-6">
      {/* Tab Bar */}
      <PosTabs />

      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h1 className="font-display text-2xl lg:text-3xl font-bold text-primary-800">
            Checkout
          </h1>
          <p className="text-primary-700/60 mt-1">
            Scan items to automatically add them to the current tab
          </p>
        </div>
      </div>

      {/* Error banner */}
      {error && (
        <ErrorDisplay
          status={getErrorType(
            error instanceof Error ? error : new Error(error),
          )}
          errorMessage={typeof error === "string" ? error : error?.message}
          onRetry={() => window.location.reload()}
          showHomeButton={false}
          showBackButton={false}
        />
      )}

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        {/* Left: Scanner input */}
        <div className="space-y-4">
          <PosScanner onScan={scanItem} />
        </div>

        {/* Right: Cart */}
        <div className="flex flex-col gap-4">
          <PosCartList
            items={items}
            loading={loading}
            onRemove={handleRemove}
          />

          {/* Cart Summary & Action */}
          <GlassCard className="!p-5 lg:!p-6 !bg-white/50 shadow-glass-lg">
            <div className="grid grid-cols-1 xl:grid-cols-2 gap-6">
              {/* Left: subtotal and offer / discount */}
              <div className="space-y-5">
                <div className="flex items-center justify-between">
                  <span className="text-base font-medium text-primary-700/80">
                    Subtotal
                  </span>
                  <span className="text-lg font-semibold text-primary-800 tabular-nums">
                    ₹{subtotal.toFixed(2)}
                  </span>
                </div>

                <div className="space-y-2">
                  <span className="block text-base font-medium text-primary-700/80">
                    Offer / Discount
                  </span>
                  <div className="flex items-center gap-3">
                    <div className="flex shrink-0 gap-1 rounded-xl bg-white/50 p-1 shadow-inner">
                      {DISCOUNT_TYPE_OPTIONS.map(({ type, label }) => (
                        <button
                          key={type}
                          type="button"
                          aria-pressed={discountType === type}
                          onClick={() => setDiscountType(activeSessionId, type)}
                          className={`h-12 px-4 rounded-lg text-base font-bold transition-all duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-400 ${discountType === type ? "bg-primary-500 text-white shadow-md" : "text-primary-700 hover:bg-white/70"}`}
                        >
                          {label}
                        </button>
                      ))}
                    </div>
                    <div className="relative flex-1 min-w-0">
                      <input
                        type="number"
                        min="0"
                        inputMode="decimal"
                        aria-label="Discount value"
                        value={discount === 0 ? "" : discount}
                        onChange={(e) =>
                          setDiscount(
                            activeSessionId,
                            Number(e.target.value) || 0,
                          )
                        }
                        className="glass-input h-12 w-full pl-4 pr-10 text-right text-lg font-semibold tabular-nums bg-white/70 border-primary-300/60"
                        placeholder="0"
                      />
                      <span className="absolute right-4 top-1/2 -translate-y-1/2 text-base font-bold text-primary-700/60 pointer-events-none">
                        {discountType === "percentage" ? "%" : "₹"}
                      </span>
                    </div>
                  </div>
                </div>
              </div>

              {/* Right: round off, amount to pay and checkout action */}
              <div className="flex flex-col gap-4">
                {roundOff !== 0 && (
                  <div className="flex items-center justify-between text-base text-primary-700/80">
                    <span>Round Off</span>
                    <span className="font-semibold text-primary-800 tabular-nums">
                      {roundOff > 0 ? "+" : "-"}₹{Math.abs(roundOff).toFixed(2)}
                    </span>
                  </div>
                )}

                <div className="rounded-2xl border border-primary-400/30 bg-primary-500/15 px-5 py-4 shadow-inner">
                  <span className="block text-sm font-semibold uppercase tracking-wider text-primary-700/80">
                    Amount to Pay
                  </span>
                  <span className="block mt-1 font-display text-3xl lg:text-4xl font-bold text-primary-900 tabular-nums">
                    ₹{total.toFixed(2)}
                  </span>
                </div>

                <GlassButton
                  onClick={() => setShowCompleteModal(true)}
                  disabled={items.length === 0 || completing}
                  className="w-full !py-4 !text-lg !rounded-2xl focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-primary-300"
                >
                  <Receipt size={20} />
                  Complete Sale
                </GlassButton>
              </div>
            </div>
          </GlassCard>
        </div>
      </div>

      {/* Complete checkout confirmation */}
      <GlassModal
        open={showCompleteModal}
        onClose={() => setShowCompleteModal(false)}
        title="Confirm Checkout"
        footer={
          <>
            <GlassButton
              variant="secondary"
              onClick={() => setShowCompleteModal(false)}
            >
              Cancel
            </GlassButton>
            <GlassButton
              onClick={handleComplete}
              loading={completing || isPrinting}
            >
              <CheckCircle2 size={16} />
              Confirm Sale
            </GlassButton>
          </>
        }
      >
        <div className="space-y-4">
          <p className="text-sm text-primary-700/70">
            You are about to complete this sale. All {items.length} item
            {items.length !== 1 ? "s" : ""} will be marked as sold and the
            session will be cleared.
          </p>
          <div className="glass-card p-4 space-y-2">
            <div className="flex justify-between text-sm text-primary-700/70">
              <span>Subtotal</span>
              <span>₹{subtotal.toFixed(2)}</span>
            </div>
            <div className="flex justify-between text-sm text-primary-700/70">
              <span>
                Offer / Discount{" "}
                {discountType === "percentage" && `(${discount}%)`}
              </span>
              <span className="text-secondary-600">
                -₹{calculatedDiscountAmount.toFixed(2)}
              </span>
            </div>
            {roundOff !== 0 && (
              <div className="flex justify-between text-sm text-primary-700/70">
                <span>Round Off</span>
                <span>
                  {roundOff > 0 ? "+" : "-"}₹{Math.abs(roundOff).toFixed(2)}
                </span>
              </div>
            )}
            <div className="flex justify-between font-display font-bold text-primary-800 text-base pt-2 border-t border-white/20">
              <span>Amount to Pay</span>
              <span>₹{total.toFixed(2)}</span>
            </div>
          </div>
        </div>
      </GlassModal>

      {/* Bill preview & share modal */}
      <GlassModal
        open={!!billData}
        onClose={closeBillPreview}
        title="Bill Preview"
        footer={
          <>
            <GlassButton variant="secondary" onClick={closeBillPreview}>
              Close
            </GlassButton>
            {shareSupported && (
              <GlassButton
                variant="secondary"
                onClick={handleShareBill}
                isLoading={sharingBill}
              >
                <Share2 size={16} />
                Share
              </GlassButton>
            )}
            <GlassButton onClick={handlePrintBill} isLoading={isPrinting}>
              <Printer size={16} />
              Print Bill
            </GlassButton>
          </>
        }
      >
        <div className="space-y-3">
          <p className="text-sm text-primary-700/70">
            Your sale is complete. Preview the A5 bill below, then print it or
            share it to a third-party app.
          </p>
          {billPreviewLoading ? (
            <div className="flex items-center justify-center h-[60vh]">
              <Loader2 className="animate-spin text-primary-500" size={32} />
            </div>
          ) : billPreviewUrl ? (
            <iframe
              src={billPreviewUrl}
              title="Bill Preview"
              className="w-full h-[60vh] rounded-xl border border-white/30 bg-white"
            />
          ) : (
            <div className="flex items-center justify-center h-[40vh] rounded-xl border border-dashed border-white/40 text-sm text-primary-700/50">
              Bill preview is unavailable.
            </div>
          )}
        </div>
      </GlassModal>
    </div>
  );
}
