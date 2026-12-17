import { Badge, Button, HStack } from "@chakra-ui/react";
import { useTranslation } from "react-i18next";
import type { AIBadge as Badge_ } from "../../api";
import { useAIEnabled, useAIRunning, useAIStore } from "../../stores/aiStore";

const palette: Record<string, string> = { passed: "green", minor: "yellow", rejected: "red", failed: "gray" };

/**
 * A token's AI status (SPEC §14.4): passed, minor issues, rejected or failed.
 * Clicking it opens the history; a failed token offers Retry (SPEC §14.10).
 */
export function AIBadge({ badge }: { badge: Badge_ }) {
  const { t } = useTranslation();
  const open = useAIStore((s) => s.openHistory);
  const startNow = useAIStore((s) => s.startNow);
  const enabled = useAIEnabled();
  const running = useAIRunning();
  const ref = { lang: badge.lang, ns: badge.ns, path: badge.path };
  const title = [t(`ai.status.${badge.status}`), badge.reason, badge.error].filter(Boolean).join(" — ");
  return (
    <HStack gap="0.5" flexShrink={0}>
      <Badge
        as="button"
        size="xs"
        colorPalette={palette[badge.status] ?? "gray"}
        cursor="pointer"
        title={title}
        aria-label={`${t(`ai.status.${badge.status}`)}: ${t("ai.actions.history")}`}
        onClick={() => void open(ref)}
        data-testid="ai-badge"
        data-status={badge.status}
      >
        AI
      </Badge>
      {badge.status === "failed" && (
        <Button size="2xs" variant="ghost" disabled={!enabled || running} onClick={() => void startNow({ kind: badge.kind as "translate", targets: [ref] })}>
          {t("ai.actions.retry")}
        </Button>
      )}
    </HStack>
  );
}
