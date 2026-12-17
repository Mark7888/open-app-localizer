import { Badge, Box, Code, HStack, Stack, Text } from "@chakra-ui/react";
import { useTranslation } from "react-i18next";
import type { Change, Commit } from "../../api";

/** How many entries of each list are shown before "and N more". */
const LIMIT = 50;

/** Lists unpushed commits and uncommitted changes: what a destructive operation would throw away (SPEC §7). */
export function LossList({ commits = [], changes = [] }: { commits?: Commit[]; changes?: Change[] }) {
  const { t } = useTranslation();
  return (
    <Stack gap="3" data-testid="loss-list">
      {commits.length > 0 && (
        <Box>
          <Text fontWeight="semibold" mb="1">
            {t("repo.loss.commits")}
          </Text>
          <Stack as="ul" gap="0.5" listStyleType="none">
            {commits.slice(0, LIMIT).map((c) => (
              <HStack as="li" key={c.hash} gap="2" fontSize="sm">
                <Code>{c.hash.slice(0, 7)}</Code>
                <Text truncate>{c.subject}</Text>
              </HStack>
            ))}
          </Stack>
          {commits.length > LIMIT && <Text fontSize="sm">{t("repo.loss.more", { count: commits.length - LIMIT })}</Text>}
        </Box>
      )}
      {changes.length > 0 && (
        <Box>
          <Text fontWeight="semibold" mb="1">
            {t("repo.loss.changes")}
          </Text>
          <Stack as="ul" gap="0.5" listStyleType="none" maxH="48" overflowY="auto">
            {changes.slice(0, LIMIT).map((c) => (
              <HStack as="li" key={`${c.kind}:${c.path}`} gap="2" fontSize="sm">
                <Badge size="sm" colorPalette={c.kind === "untracked" ? "gray" : c.kind === "deleted" ? "red" : "orange"}>
                  {t(`repo.loss.kind.${c.kind}`)}
                </Badge>
                <Text truncate fontFamily="mono">
                  {c.origPath ? t("repo.loss.renamedFrom", { path: c.path, from: c.origPath }) : c.path}
                </Text>
              </HStack>
            ))}
          </Stack>
          {changes.length > LIMIT && <Text fontSize="sm">{t("repo.loss.more", { count: changes.length - LIMIT })}</Text>}
        </Box>
      )}
    </Stack>
  );
}
