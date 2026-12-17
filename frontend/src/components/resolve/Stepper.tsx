import { Badge, Box, Button, HStack, Text } from "@chakra-ui/react";
import { Check, ChevronRight, CloudUpload, GitCommitHorizontal } from "lucide-react";
import { Fragment } from "react";
import { useTranslation } from "react-i18next";
import type { StepInfo } from "../../api";
import { useEditorStore } from "../../stores/editorStore";
import { useRepoStore } from "../../stores/repoStore";

/** The stepper's Apply stage: no step has work (resolve.Step 5 in Go). */
const STEP_APPLY = 5;

/**
 * One numbered step: ✓ when it has nothing (left) to do, its number
 * otherwise. Disk state cannot tell a finished step from one that never had
 * work, so "nothing to do" is said only of steps after the current one, or
 * of every step once none has work (SPEC §12.1).
 */
function StepItem({ info, current: currentStep }: { info: StepInfo; current: number }) {
  const { t } = useTranslation();
  const current = info.status === "current";
  const done = info.status === "done";
  const nothingToDo = done && (info.step > currentStep || currentStep === STEP_APPLY);
  return (
    <HStack
      gap="1.5"
      px="2"
      py="1"
      rounded="md"
      bg={current ? "blue.subtle" : undefined}
      color={current ? "blue.fg" : done ? "fg.muted" : undefined}
      aria-current={current ? "step" : undefined}
      data-testid={`step-${info.step}`}
      data-status={info.status}
    >
      <Box
        w="5"
        h="5"
        rounded="full"
        display="flex"
        alignItems="center"
        justifyContent="center"
        fontSize="xs"
        fontWeight="bold"
        borderWidth="1px"
        borderColor={current ? "blue.solid" : "border"}
        bg={current ? "blue.solid" : undefined}
        color={current ? "white" : undefined}
      >
        {done ? <Check size={12} /> : info.step}
      </Box>
      <Text fontSize="sm" fontWeight={current ? "semibold" : undefined}>
        {t(`resolve.steps.${info.step}`)}
      </Text>
      {done ? (
        nothingToDo && (
          <Text fontSize="xs" color="fg.subtle">
            {t("resolve.nothingToDo")}
          </Text>
        )
      ) : (
        <Badge size="sm" colorPalette={current ? "blue" : "gray"}>
          {t("resolve.count", { count: info.count })}
        </Badge>
      )}
    </HStack>
  );
}

/**
 * The stepper (SPEC §12.1): ① Language changes → ② Renames → ③ Deletions →
 * ④ Translations → Apply → Push, computed from disk by Go. Only the current
 * step is worked on; Apply opens the commit dialog once nothing is left.
 */
export function Stepper({ onApply }: { onApply: () => void }) {
  const { t } = useTranslation();
  const resolve = useEditorStore((s) => s.overview?.resolve);
  const remote = useRepoStore((s) => s.state?.remote);
  const busy = useRepoStore((s) => s.busy);
  const push = useRepoStore((s) => s.push);
  if (!resolve) return null;
  const canPush = !!remote && (remote.ahead > 0 || !remote.hasUpstream);
  return (
    <HStack as="nav" aria-label={t("resolve.label")} px="3" py="1.5" gap="1" borderBottomWidth="1px" wrap="wrap" data-testid="stepper">
      {resolve.steps.map((s) => (
        <Fragment key={s.step}>
          <StepItem info={s} current={resolve.current} />
          <ChevronRight size={14} aria-hidden />
        </Fragment>
      ))}
      <Button
        size="xs"
        colorPalette="green"
        variant={resolve.canApply ? "solid" : "outline"}
        disabled={!resolve.canApply}
        title={resolve.canApply ? t("resolve.applyTitle") : t("resolve.applyBlocked")}
        onClick={onApply}
        aria-current={resolve.current === STEP_APPLY ? "step" : undefined}
      >
        <GitCommitHorizontal size={14} />
        {t("resolve.apply")}
      </Button>
      <ChevronRight size={14} aria-hidden />
      <Button size="xs" colorPalette="blue" variant={canPush ? "solid" : "outline"} disabled={!canPush || busy !== ""} loading={busy === "push"} onClick={() => void push()}>
        <CloudUpload size={14} />
        {t("resolve.push")}
      </Button>
    </HStack>
  );
}
