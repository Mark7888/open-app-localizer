import { Alert, Badge, Box, Button, CloseButton, Code, HStack, Progress, Spinner, Stack, Text } from "@chakra-ui/react";
import { useTranslation } from "react-i18next";
import type { AICall, AIKind } from "../../api";
import { formatCost, useAIStore } from "../../stores/aiStore";
import { useEditorStore } from "../../stores/editorStore";
import { Modal } from "../repo/Modal";

function kindLabel(t: (k: string) => string, kind: string): string {
  return t(`ai.kind.${kind as AIKind}`);
}

/** The cost confirmation before a run (SPEC §14.9). */
export function EstimateDialog() {
  const { t } = useTranslation();
  const pending = useAIStore((s) => s.pending);
  const confirm = useAIStore((s) => s.confirm);
  const dismiss = useAIStore((s) => s.dismissPending);
  const overview = useEditorStore((s) => s.overview);
  if (!pending) return null;
  const e = pending.estimate;
  const names = e.languages.map((c) => overview?.languages.find((l) => l.code === c)?.name ?? c).join(", ");
  const review = e.kind === "review";
  return (
    <Modal
      open
      title={t("ai.estimate.title", { kind: kindLabel(t, e.kind) })}
      onClose={dismiss}
      actions={
        <Button colorPalette="blue" onClick={() => void confirm()}>
          {t("ai.estimate.start")}
        </Button>
      }
    >
      <Stack gap="2" data-testid="ai-estimate">
        <Text>{t("ai.estimate.tokens", { count: e.estimate.tokens, languages: names })}</Text>
        <Text fontSize="sm" color="fg.muted">
          {review ? t("ai.estimate.reviewModel", { reviewer: e.reviewer }) : t("ai.estimate.models", { translator: e.translator, reviewer: e.reviewer, rounds: e.maxRounds })}
        </Text>
        {e.estimate.known ? (
          <>
            <Text fontWeight="semibold">
              {e.estimate.min === e.estimate.max
                ? t("ai.estimate.single", { min: formatCost(e.estimate.min) })
                : t("ai.estimate.range", { min: formatCost(e.estimate.min), max: formatCost(e.estimate.max) })}
            </Text>
            <Text fontSize="sm">{t("ai.estimate.cap", { cap: formatCost(e.cap) })}</Text>
          </>
        ) : (
          <Text color="fg.warning">{t("ai.estimate.unknown")}</Text>
        )}
        {!review && (
          <Text fontSize="sm" color="fg.muted">
            {t("ai.estimate.approval")}
          </Text>
        )}
      </Stack>
    </Modal>
  );
}

/** The spending cap's question (SPEC §14.9): how much was spent, what is left, Continue or Stop. */
export function CapDialog() {
  const { t } = useTranslation();
  const paused = useAIStore((s) => (s.run?.running ? s.run.progress.paused : null));
  const answer = useAIStore((s) => s.answerCap);
  if (!paused) return null;
  return (
    <Modal
      open
      role="alertdialog"
      title={t("ai.cap.title")}
      closeLabel={t("ai.cap.stop")}
      onClose={() => void answer(false)}
      actions={
        <Button colorPalette="blue" onClick={() => void answer(true)}>
          {t("ai.cap.continue")}
        </Button>
      }
    >
      <Stack gap="2">
        <Text>{t("ai.cap.body", { spent: formatCost(paused.spent), left: Math.max(1, Math.round(paused.left * 100)) })}</Text>
        {paused.rest.known && <Text>{t("ai.cap.rest", { min: formatCost(paused.rest.min), max: formatCost(paused.rest.max) })}</Text>}
      </Stack>
    </Modal>
  );
}

function pct(done: number, total: number): number {
  return total > 0 ? Math.round((done / total) * 100) : 0;
}

/** The progress panel (SPEC §14.8): overall and per-language bars, model, running cost and Cancel. */
export function ProgressPanel() {
  const { t } = useTranslation();
  const run = useAIStore((s) => s.run);
  const dismissed = useAIStore((s) => s.dismissed);
  const cancel = useAIStore((s) => s.cancel);
  const dismiss = useAIStore((s) => s.dismiss);
  const startNow = useAIStore((s) => s.startNow);
  const overview = useEditorStore((s) => s.overview);
  if (!run || (!run.running && (dismissed || !run.finished))) return null;
  const p = run.progress;
  const cost = p.costKnown ? t("ai.progress.cost", { cost: formatCost(p.cost) }) : t("ai.progress.costAtLeast", { cost: formatCost(p.cost) });
  const failed = (overview?.ai ?? []).some((b) => b.status === "failed" && b.kind === p.kind);
  return (
    <Box px="3" py="2" borderBottomWidth="1px" bg="bg.panel" data-testid="ai-progress" aria-live="polite">
      <Stack gap="1.5">
        <HStack gap="3" wrap="wrap">
          {run.running && <Spinner size="sm" />}
          <Text fontWeight="semibold" fontSize="sm">
            {t("ai.progress.title", { kind: kindLabel(t, p.kind) })}
          </Text>
          <Text fontSize="sm">{t("ai.progress.overall", { done: p.done, tokens: p.tokens })}</Text>
          {run.running && p.phase && (
            <Text fontSize="sm" color="fg.muted">
              {t(`ai.progress.${p.phase}`)} · {t("ai.progress.round", { round: p.round, max: p.maxRounds })}
              {p.model && ` · ${t("ai.progress.model", { model: p.model })}`}
            </Text>
          )}
          <Text fontSize="sm" data-testid="ai-cost">
            {cost}
          </Text>
          <Box flex="1" />
          {run.running ? (
            <Button size="xs" variant="outline" onClick={() => void cancel()}>
              {t("ai.progress.cancel")}
            </Button>
          ) : (
            <>
              {failed && (
                <Button size="xs" variant="outline" onClick={() => void startNow({ kind: p.kind as AIKind, failed: true })}>
                  {t("ai.actions.retryAll")}
                </Button>
              )}
              <CloseButton size="xs" aria-label={t("app.close")} onClick={dismiss} />
            </>
          )}
        </HStack>
        <Progress.Root value={pct(p.done, p.tokens)} size="xs" aria-label={t("ai.progress.overall", { done: p.done, tokens: p.tokens })}>
          <Progress.Track>
            <Progress.Range />
          </Progress.Track>
        </Progress.Root>
        {run.running && (p.languages ?? []).length > 1 && (
          <HStack gap="4" wrap="wrap">
            {(p.languages ?? []).map((l) => (
              <Stack key={l.lang} gap="0.5" minW="40">
                <Text fontSize="xs">{t("ai.progress.language", { name: l.name || l.lang, done: l.done, tokens: l.tokens })}</Text>
                <Progress.Root value={pct(l.done, l.tokens)} size="xs">
                  <Progress.Track>
                    <Progress.Range />
                  </Progress.Track>
                </Progress.Root>
              </Stack>
            ))}
          </HStack>
        )}
        {run.running && p.paused && <Text fontSize="sm">{t("ai.progress.paused")}</Text>}
        {!run.running && (
          <Text fontSize="sm" color={run.error ? "fg.error" : undefined}>
            {run.error ? t("ai.progress.stopped", { error: run.error }) : run.cancelled ? t("ai.progress.cancelled") : t("ai.progress.finished")}{" "}
            {t("ai.progress.summary", { passed: p.passed, minor: p.minor, rejected: p.rejected, failed: p.failed })}
          </Text>
        )}
      </Stack>
    </Box>
  );
}

/** Why the last AI action could not start. */
export function AIErrorAlert() {
  const { t } = useTranslation();
  const error = useAIStore((s) => s.error);
  const clear = useAIStore((s) => s.clearError);
  if (!error) return null;
  return (
    <Alert.Root status="error" rounded="0" data-testid="ai-error">
      <Alert.Indicator />
      <Alert.Description flex="1" whiteSpace="pre-wrap">
        {error}
      </Alert.Description>
      <CloseButton size="sm" aria-label={t("app.close")} onClick={clear} />
    </Alert.Root>
  );
}

function CallEntry({ c }: { c: AICall }) {
  const { t } = useTranslation();
  const v = c.verdict;
  return (
    <Stack gap="1" borderWidth="1px" rounded="md" p="2" fontSize="sm" data-testid="history-call">
      <HStack gap="2" wrap="wrap">
        <Badge size="sm">{t("ai.history.round", { round: c.round })}</Badge>
        <Text fontWeight="semibold">{t(`ai.history.role.${c.role}`)}</Text>
        {c.model && <Code size="sm">{c.model}</Code>}
      </HStack>
      {c.output && (
        <Text>
          <Text as="span" color="fg.muted">
            {t("ai.history.output")}:{" "}
          </Text>
          <Text as="span" whiteSpace="pre-wrap">
            {c.output}
          </Text>
        </Text>
      )}
      {v && (
        <Stack gap="0.5">
          <Text color={v.pass ? "fg.success" : v.severity === "major" ? "fg.error" : "fg.warning"}>
            {v.pass ? t("ai.history.pass") : t("ai.history.fail", { severity: v.severity })}
            {v.reason && ` — ${v.reason}`}
          </Text>
          {v.suggestedFix && <Text color="fg.muted">{t("ai.history.suggested", { fix: v.suggestedFix })}</Text>}
        </Stack>
      )}
      {c.error && <Text color="fg.error">{t("ai.history.error", { error: c.error })}</Text>}
      {c.role !== "check" && (
        <Text fontSize="xs" color="fg.muted">
          {t("ai.history.usage", {
            prompt: c.usage.promptTokens,
            completion: c.usage.completionTokens,
            cost: c.usage.costKnown ? formatCost(c.usage.cost) : t("ai.history.costUnknown"),
            count: c.keys,
          })}
        </Text>
      )}
      {c.input && (
        <details>
          <summary>
            <Text as="span" fontSize="xs" color="fg.muted">
              {t("ai.history.input")}
            </Text>
          </summary>
          <Code display="block" whiteSpace="pre-wrap" fontSize="xs" p="2">
            {c.input}
          </Code>
        </details>
      )}
    </Stack>
  );
}

/** A token's translator ↔ reviewer exchanges (SPEC §14.5). */
export function HistoryModal() {
  const { t } = useTranslation();
  const of = useAIStore((s) => s.historyOf);
  const history = useAIStore((s) => s.history);
  const error = useAIStore((s) => s.historyError);
  const close = useAIStore((s) => s.closeHistory);
  if (!of) return null;
  const key = of.path.split("\u001f").join(".");
  return (
    <Modal open size="lg" title={t("ai.history.title", { key: of.ns ? `${of.ns}:${key}` : key })} closeLabel={t("app.close")} onClose={close}>
      {error ? (
        <Text color="fg.error">{error}</Text>
      ) : !history ? (
        <HStack>
          <Spinner size="sm" />
          <Text>{t("ai.history.loading")}</Text>
        </HStack>
      ) : (
        <Stack gap="2">
          {history.calls.map((c, i) => (
            <CallEntry key={i} c={c} />
          ))}
        </Stack>
      )}
    </Modal>
  );
}
