import { QueryClient } from "@tanstack/react-query";
import { QUERY_GC_TIME_MS, QUERY_STALE_TIME_MS } from "../constants";

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: QUERY_STALE_TIME_MS, // Data is fresh for this period before a refetch is triggered
      gcTime: QUERY_GC_TIME_MS, // Unused cache entries are garbage collected after this
      refetchOnWindowFocus: false, // Don't refetch on tab switch
      retry: 2, // Retry failed requests twice (3 total attempts)
    },
  },
});

export const dashboardKeys = {
  all: ["dashboard"],
  stats: () => [...dashboardKeys.all, "stats"],
};

export const inventoryKeys = {
  all: ["inventory"],
  products: (search = "") => [...inventoryKeys.all, "products", search],
  productItems: (productId) => [
    ...inventoryKeys.all,
    "productItems",
    productId,
  ],
  draftBatches: () => [...inventoryKeys.all, "draftBatches"],
};
