import { getStore } from "@netlify/blobs";
import { handle } from "../../core.mjs";
export default req => {
  const s = getStore({ name: "house-rules", consistency: "strong" });
  return handle(req, { get: k => s.get(k, { type: "json" }), set: (k, v) => s.setJSON(k, v), del: k => s.delete(k) }, process.env.SETUP_CODE || "");
};
export const config = { path: "/api" };
