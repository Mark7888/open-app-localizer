import { Code, HStack, Spinner, Stack, Text } from "@chakra-ui/react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, errorMessage, type Commit } from "../../api";
import { Modal } from "./Modal";

/** The list of unpushed commits: subject, hash, author, time and files (SPEC §17.5). It loads them when it mounts. */
export function UnpushedDialog({ onClose }: { onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const [commits, setCommits] = useState<Commit[] | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    let live = true;
    api.session
      .unpushed()
      .then((c) => live && setCommits(c))
      .catch((e: unknown) => live && setError(errorMessage(e)));
    return () => {
      live = false;
    };
  }, []);

  const when = (v: unknown) => new Date(String(v)).toLocaleString(i18n.language);
  return (
    <Modal open title={t("repo.unpushed.title")} closeLabel={t("app.close")} onClose={onClose} size="lg">
      {commits === null && !error && <Spinner />}
      {error && <Text color="fg.error">{error}</Text>}
      {commits?.length === 0 && <Text>{t("repo.unpushed.none")}</Text>}
      <Stack gap="4">
        {commits?.map((c) => (
          <Stack key={c.hash} gap="1" data-testid="unpushed-commit">
            <HStack gap="2">
              <Code>{c.hash.slice(0, 7)}</Code>
              <Text fontWeight="medium">{c.subject}</Text>
            </HStack>
            <Text fontSize="sm" color="fg.muted">
              {t("repo.unpushed.by", { author: c.author, time: when(c.time) })} · {t("repo.unpushed.files", { count: c.files.length })}
            </Text>
            <Stack gap="0" fontFamily="mono" fontSize="xs" pl="2">
              {c.files.map((f) => (
                <Text key={f} truncate>
                  {f}
                </Text>
              ))}
            </Stack>
          </Stack>
        ))}
      </Stack>
    </Modal>
  );
}
