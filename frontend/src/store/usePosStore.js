import { create } from "zustand";
import { persist } from "zustand/middleware";

/**
 * @typedef {Object} PosSession
 * @property {string} id - Unique identifier for the checkout session.
 * @property {Array} items - Array of items scanned into this session.
 * @property {number} discount - The discount value.
 * @property {string} discountType - 'rupees' or 'percentage'.
 * @property {Object|null} clientDetails - Optional customer details for the session.
 */

/**
 * Generates a unique, randomized session ID.
 * @returns {string} The generated session ID.
 */
function generateSessionId() {
  const timestamp = Date.now().toString(36);

  if (
    !globalThis.crypto ||
    typeof globalThis.crypto.getRandomValues !== "function"
  ) {
    throw new Error(
      "Secure random number generation is not available in this environment.",
    );
  }

  const randomPart = Array.from(
    globalThis.crypto.getRandomValues(new Uint32Array(3)),
  )
    .map((value) => value.toString(36))
    .join("")
    .slice(0, 6);

  return `pos-${timestamp}-${randomPart}`;
}

/**
 * Creates a fresh, empty POS session object.
 * @returns {PosSession}
 */
const createNewSession = () => ({
  id: generateSessionId(),
  items: [],
  discount: 0,
  discountType: "rupees",
  clientDetails: null,
});

/**
 * Zustand store for managing multiple concurrent POS checkout sessions.
 * Provides actions to add, remove, and switch between tabs, as well as
 * syncing cart items with the backend state.
 */
export const usePosStore = create(
  persist(
    (set) => {
      const initialSession = createNewSession();

      return {
        /** @type {PosSession[]} */
        sessions: [initialSession],
        /** @type {string} */
        activeSessionId: initialSession.id,

        /**
         * Adds a new empty session and makes it the active session.
         */
        addSession: () =>
          set((state) => {
            const newSession = createNewSession();
            return {
              sessions: [...state.sessions, newSession],
              activeSessionId: newSession.id,
            };
          }),

        /**
         * Removes a session by ID. If it's the last session, creates a fallback session.
         * If the active session is removed, switches to the previous session in the list.
         * @param {string} id - The ID of the session to remove.
         */
        removeSession: (id) =>
          set((state) => {
            const newSessions = state.sessions.filter((s) => s.id !== id);
            // If we close the last session, create a new empty one
            if (newSessions.length === 0) {
              const fallbackSession = createNewSession();
              return {
                sessions: [fallbackSession],
                activeSessionId: fallbackSession.id,
              };
            }
            // If we closed the active session, switch to the last available session
            const nextActiveId =
              state.activeSessionId === id
                ? newSessions[newSessions.length - 1].id
                : state.activeSessionId;

            return {
              sessions: newSessions,
              activeSessionId: nextActiveId,
            };
          }),

        /**
         * Sets the currently active session ID.
         * @param {string} id - The ID of the session to make active.
         */
        setActiveSession: (id) => set({ activeSessionId: id }),

        /**
         * Synchronizes the items for a specific session with the backend data.
         * @param {string} sessionId - The ID of the session.
         * @param {Array} items - The new array of items.
         */
        syncItems: (sessionId, items) =>
          set((state) => ({
            sessions: state.sessions.map((s) =>
              s.id === sessionId ? { ...s, items } : s,
            ),
          })),

        /**
         * Sets the flat discount amount for a specific session.
         * @param {string} sessionId - The ID of the session.
         * @param {number} discount - The discount value.
         */
        setDiscount: (sessionId, discount) =>
          set((state) => ({
            sessions: state.sessions.map((s) =>
              s.id === sessionId ? { ...s, discount } : s,
            ),
          })),

        /**
         * Sets the discount type for a specific session.
         * @param {string} sessionId - The ID of the session.
         * @param {string} discountType - 'rupees' or 'percentage'.
         */
        setDiscountType: (sessionId, discountType) =>
          set((state) => ({
            sessions: state.sessions.map((s) =>
              s.id === sessionId ? { ...s, discountType } : s,
            ),
          })),

        /**
         * Clears all items and resets discount from a specific session (e.g., after completing a checkout).
         * @param {string} sessionId - The ID of the session.
         */
        clearSessionItems: (sessionId) =>
          set((state) => ({
            sessions: state.sessions.map((s) =>
              s.id === sessionId
                ? { ...s, items: [], discount: 0, discountType: "rupees" }
                : s,
            ),
          })),
      };
    },
    {
      name: "pos-store-storage", // Key used for localStorage
    },
  ),
);
