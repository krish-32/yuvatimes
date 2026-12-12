import axios from "axios";

const API_BASE_URL = "https://yuvatimes.onrender.com";

const api = axios.create({
  baseURL: API_BASE_URL,
  headers: {
    "Content-Type": "application/json",
  },
  // // Abort requests that hang so optimistic UI rollback always fires.
  // timeout: 15000,
});

// Response interceptor — unwrap data, normalize errors
api.interceptors.response.use(
  (response) => response.data,
  (error) => {
    const serverMessage =
      error.response?.data?.message || error.response?.data?.error;
    const fallback = error.response
      ? "Something went wrong. Please try again."
      : "We can't reach the server. Check your internet connection and try again.";
    const normalized = new Error(serverMessage || fallback);
    normalized.code = error.code;
    return Promise.reject(normalized);
  },
);

export default api;
