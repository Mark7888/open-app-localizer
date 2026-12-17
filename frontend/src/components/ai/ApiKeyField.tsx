import { Alert, Button, Field, HStack, Input, Link, Stack, Text } from "@chakra-ui/react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "../../api";
import { useAIStore } from "../../stores/aiStore";

const KEYS_URL = "https://openrouter.ai/keys";

/**
 * The OpenRouter API key (SPEC §4.3, §5): checked with a call that costs
 * nothing before it is saved in the keychain. The key is never shown again.
 */
export function ApiKeyField({ onSaved }: { onSaved?: () => void }) {
  const { t } = useTranslation();
  const key = useAIStore((s) => s.key);
  const loadKey = useAIStore((s) => s.loadKey);
  const saveKey = useAIStore((s) => s.saveKey);
  const removeKey = useAIStore((s) => s.removeKey);
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  useEffect(() => void loadKey(), [loadKey]);

  const submit = async () => {
    setBusy(true);
    setError("");
    setSaved(false);
    const err = await saveKey(input.trim());
    setBusy(false);
    if (err) {
      setError(err);
      return;
    }
    setInput("");
    setSaved(true);
    onSaved?.();
  };

  return (
    <Stack gap="3">
      {key?.error && (
        <Alert.Root status="warning">
          <Alert.Indicator />
          <Alert.Description>{t("ai.key.keychain", { error: key.error })}</Alert.Description>
        </Alert.Root>
      )}
      <Text fontSize="sm" data-testid="key-status">
        {key?.set ? t("ai.key.set") : t("ai.key.notSet")} {key?.set && t("ai.key.replace")}
      </Text>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <Field.Root invalid={!!error}>
          <Field.Label>{t("ai.key.label")}</Field.Label>
          <HStack w="full">
            <Input
              type="password"
              autoComplete="off"
              fontFamily="mono"
              placeholder={t("ai.key.placeholder")}
              value={input}
              onChange={(e) => setInput(e.target.value)}
            />
            <Button type="submit" colorPalette="blue" loading={busy} loadingText={t("ai.key.checking")} disabled={input.trim() === ""}>
              {t("ai.key.save")}
            </Button>
          </HStack>
          {error && <Field.ErrorText>{error}</Field.ErrorText>}
        </Field.Root>
      </form>
      {saved && (
        <Text fontSize="sm" color="fg.success">
          {t("ai.key.saved")}
        </Text>
      )}
      <HStack gap="4">
        <Link
          href={KEYS_URL}
          colorPalette="blue"
          fontSize="sm"
          onClick={(e) => {
            e.preventDefault();
            void api.system.openURL(KEYS_URL);
          }}
        >
          {t("ai.key.getKey")}
        </Link>
        {key?.set && (
          <Button size="xs" variant="outline" colorPalette="red" onClick={() => void removeKey()}>
            {t("ai.key.remove")}
          </Button>
        )}
      </HStack>
    </Stack>
  );
}
