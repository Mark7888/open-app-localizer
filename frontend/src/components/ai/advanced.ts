import type { AIAdvanced } from "../../api";

/** An empty Advanced block: every option at the model's default. */
export function noAdvanced(): AIAdvanced {
  return { provider: {} } as AIAdvanced;
}
