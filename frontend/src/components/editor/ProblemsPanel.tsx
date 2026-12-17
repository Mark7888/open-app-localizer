import { Badge, Box, Button, HStack, Stack, Text } from "@chakra-ui/react";
import { observeElementRect, useVirtualizer } from "@tanstack/react-virtual";
import { ChevronDown, ChevronUp, CircleAlert, TriangleAlert } from "lucide-react";
import { useRef } from "react";
import { useTranslation } from "react-i18next";
import type { Problem } from "../../api";
import { shortcut, useIsMac } from "../../platform";
import { useEditorStore } from "../../stores/editorStore";

const ROW_HEIGHT = 28;
const PANEL_HEIGHT = 220;

function where(p: Problem): string {
  const parts = [p.file];
  if (p.key) parts.push(p.key);
  if (p.line) parts.push(`${p.line}:${p.column}`);
  return parts.join(" · ");
}

/** The VS Code-style problems panel at the bottom (SPEC §13): counts, the list, click to jump. */
export function ProblemsPanel() {
  const { t } = useTranslation();
  const mac = useIsMac();
  const problems = useEditorStore((s) => s.overview?.problems ?? []);
  const open = useEditorStore((s) => s.problemsOpen);
  const setOpen = useEditorStore((s) => s.setProblemsOpen);
  const jumpTo = useEditorStore((s) => s.jumpTo);
  const scroller = useRef<HTMLDivElement | null>(null);
  // The virtualiser keeps its own mutable state, so the React Compiler leaves this component alone; that is expected.
  // eslint-disable-next-line react-hooks/incompatible-library
  const virtualizer = useVirtualizer({
    count: open ? problems.length : 0,
    getScrollElement: () => scroller.current,
    estimateSize: () => ROW_HEIGHT,
    overscan: 10,
    observeElementRect: (instance, cb) =>
      observeElementRect(instance, (rect) => cb(rect.height > 0 ? rect : { width: rect.width, height: PANEL_HEIGHT })),
  });
  const errors = problems.filter((p) => p.level === "error").length;
  const warnings = problems.length - errors;

  return (
    <Stack gap="0" borderTopWidth="1px" flexShrink={0}>
      <Button
        variant="ghost"
        size="sm"
        justifyContent="flex-start"
        rounded="0"
        onClick={() => setOpen(!open)}
        aria-expanded={open}
        title={t("editor.problems.toggle", { shortcut: shortcut(mac, "M", true) })}
      >
        {open ? <ChevronDown size={14} /> : <ChevronUp size={14} />}
        {t("editor.problems.title")}
        <Badge colorPalette="red" variant={errors ? "solid" : "subtle"} size="xs" aria-label={t("editor.counts.errors", { count: errors })}>
          {errors}
        </Badge>
        <Badge colorPalette="orange" variant="subtle" size="xs" aria-label={t("editor.counts.warnings", { count: warnings })}>
          {warnings}
        </Badge>
      </Button>
      {open && (
        <Box ref={scroller} h={`${PANEL_HEIGHT}px`} overflowY="auto" borderTopWidth="1px" data-testid="problems-list">
          {problems.length === 0 ? (
            <Text p="3" fontSize="sm" color="fg.muted">
              {t("editor.problems.none")}
            </Text>
          ) : (
            <Box position="relative" h={`${virtualizer.getTotalSize()}px`}>
              {virtualizer.getVirtualItems().map((item) => {
                const p = problems[item.index];
                if (!p) return null;
                const jumpable = p.lang !== "";
                return (
                  <HStack
                    key={p.id}
                    as={jumpable ? "button" : "div"}
                    position="absolute"
                    top="0"
                    left="0"
                    w="100%"
                    h={`${ROW_HEIGHT}px`}
                    transform={`translateY(${item.start}px)`}
                    px="3"
                    gap="2"
                    textAlign="left"
                    fontSize="sm"
                    cursor={jumpable ? "pointer" : "default"}
                    _hover={jumpable ? { bg: "bg.muted" } : undefined}
                    onClick={jumpable ? () => void jumpTo(p) : undefined}
                    data-testid="problem"
                  >
                    <Box color={p.level === "error" ? "fg.error" : "fg.warning"} flexShrink={0}>
                      {p.level === "error" ? <CircleAlert size={14} /> : <TriangleAlert size={14} />}
                    </Box>
                    <Text truncate flex="1" title={p.message}>
                      {p.message}
                    </Text>
                    {p.blocks && (
                      <Text fontSize="xs" color="fg.muted" flexShrink={0}>
                        {t("editor.problems.blocks")}
                      </Text>
                    )}
                    <Text fontSize="xs" color="fg.muted" fontFamily="mono" flexShrink={0} maxW="40%" truncate>
                      {where(p)}
                    </Text>
                  </HStack>
                );
              })}
            </Box>
          )}
        </Box>
      )}
    </Stack>
  );
}
