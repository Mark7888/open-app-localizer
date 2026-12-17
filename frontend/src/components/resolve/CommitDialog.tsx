import { Alert, Badge, Box, Button, Center, Code, HStack, Spinner, Stack, Text, Textarea } from "@chakra-ui/react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, errorMessage, type ApplyInfo } from "../../api";
import { useEditorStore } from "../../stores/editorStore";
import { useRepoStore } from "../../stores/repoStore";
import { Modal } from "../repo/Modal";

/**
 * The commit dialog (SPEC §17.2): an editable message pre-filled from the
 * change summary, the files the commit will contain and the author. Commit
 * runs Apply, which commits only the project folder and
 * .openapplocalizer.json.
 */
export function CommitDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation();
  const applied = useEditorStore((s) => s.applied);
  const setRepoState = useRepoStore((s) => s.setState);
  const [info, setInfo] = useState<ApplyInfo | null>(null);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let live = true;
    api.editor
      .applyInfo()
      .then((i) => {
        if (!live) return;
        setInfo(i);
        setMessage(i.message);
      })
      .catch((e: unknown) => live && setError(errorMessage(e)));
    return () => {
      live = false;
    };
  }, []);

  const commit = async () => {
    setBusy(true);
    setError("");
    try {
      const r = await api.editor.apply(message);
      setRepoState(r.state);
      await applied(r);
      onClose();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const blocked = !info || info.unfinished || !!info.authorError || info.files.length === 0 || message.trim() === "";
  return (
    <Modal
      open
      size="lg"
      title={t("commit.title")}
      onClose={onClose}
      actions={
        <Button colorPalette="green" loading={busy} disabled={blocked} onClick={() => void commit()}>
          {t("commit.commit")}
        </Button>
      }
    >
      {!info && !error ? (
        <Center gap="2" py="6">
          <Spinner size="sm" />
          <Text>{t("commit.loading")}</Text>
        </Center>
      ) : (
        <Stack gap="4">
          {error && (
            <Alert.Root status="error">
              <Alert.Indicator />
              <Alert.Description whiteSpace="pre-wrap">{error}</Alert.Description>
            </Alert.Root>
          )}
          {info?.unfinished && (
            <Alert.Root status="warning">
              <Alert.Indicator />
              <Alert.Description>{t("commit.unfinished")}</Alert.Description>
            </Alert.Root>
          )}
          {info && (
            <>
              <Stack gap="1">
                <Text fontWeight="semibold" fontSize="sm">
                  {t("commit.message")}
                </Text>
                <Textarea aria-label={t("commit.message")} value={message} autoresize rows={2} onChange={(e) => setMessage(e.target.value)} />
              </Stack>
              <Stack gap="1">
                <Text fontWeight="semibold" fontSize="sm">
                  {t("commit.author")}
                </Text>
                {info.authorError ? (
                  <Alert.Root status="error">
                    <Alert.Indicator />
                    <Alert.Description whiteSpace="pre-wrap">{info.authorError}</Alert.Description>
                  </Alert.Root>
                ) : (
                  <Text fontSize="sm" data-testid="commit-author">
                    {info.author.name} &lt;{info.author.email}&gt;
                  </Text>
                )}
              </Stack>
              <Stack gap="1">
                <Text fontWeight="semibold" fontSize="sm">
                  {t("commit.files")}
                </Text>
                {info.files.length === 0 ? (
                  <Text fontSize="sm" color="fg.muted">
                    {t("commit.noFiles")}
                  </Text>
                ) : (
                  <Box maxH="40" overflowY="auto" borderWidth="1px" rounded="md" p="2">
                    <Stack as="ul" gap="1" data-testid="commit-files">
                      {info.files.map((f) => (
                        <HStack as="li" key={f.path} gap="2">
                          <Badge size="sm" minW="16" justifyContent="center">
                            {t(`commit.kind.${f.kind}`, { defaultValue: f.kind })}
                          </Badge>
                          <Code size="sm" wordBreak="break-all">
                            {f.path}
                          </Code>
                        </HStack>
                      ))}
                    </Stack>
                  </Box>
                )}
                <Text fontSize="xs" color="fg.muted">
                  {t("commit.only")}
                </Text>
              </Stack>
            </>
          )}
        </Stack>
      )}
    </Modal>
  );
}
