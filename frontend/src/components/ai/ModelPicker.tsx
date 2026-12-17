import { Box, Button, HStack, Input, Spinner, Stack, Text } from "@chakra-ui/react";
import { RefreshCw } from "lucide-react";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import type { AIModel } from "../../api";
import { formatPrice, useAIStore } from "../../stores/aiStore";

/** How many matches the list shows at once; typing narrows the rest. */
const MAX_SHOWN = 100;

/** A model's price and context size in one line. */
export function ModelFacts({ m }: { m: AIModel }) {
  const { t } = useTranslation();
  return (
    <Text as="span" fontSize="xs" color="fg.muted">
      {t("ai.models.price", { input: formatPrice(m.promptPrice), output: formatPrice(m.completionPrice) })}
      {m.contextLength > 0 && ` · ${t("ai.models.context", { count: Math.round(m.contextLength / 1000) })}`}
    </Text>
  );
}

interface Props {
  label: string;
  /** The model ID; "" is none (or the global setting, with globalLabel). */
  value: string;
  onChange: (id: string) => void;
  /** Offers "Use global" (repo overrides): choosing it sets "". */
  globalLabel?: string;
  disabled?: boolean;
}

/**
 * A searchable model picker (SPEC §14.2): OpenRouter's models that support
 * structured output, with price and context size.
 */
export function ModelPicker({ label, value, onChange, globalLabel, disabled }: Props) {
  const { t } = useTranslation();
  const models = useAIStore((s) => s.models);
  const loading = useAIStore((s) => s.modelsLoading);
  const error = useAIStore((s) => s.modelsError);
  const load = useAIStore((s) => s.loadModels);
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const q = query.trim().toLowerCase();
  const matches = useMemo(
    () => (models ?? []).filter((m) => !q || m.id.toLowerCase().includes(q) || m.name.toLowerCase().includes(q)),
    [models, q],
  );
  const current = models?.find((m) => m.id === value);

  const choose = (id: string) => {
    onChange(id);
    setOpen(false);
    setQuery("");
  };

  return (
    <Stack gap="1">
      <HStack gap="2" align="center">
        <Stack gap="0" flex="1" minW="0">
          <Text fontSize="sm" data-testid="model-current">
            {value ? (current ? `${current.name} (${current.id})` : value) : (globalLabel ?? t("ai.models.none"))}
          </Text>
          {current && <ModelFacts m={current} />}
        </Stack>
        <Button
          size="xs"
          variant="outline"
          disabled={disabled}
          aria-label={`${label}: ${t("ai.models.choose")}`}
          aria-expanded={open}
          onClick={() => {
            setOpen(!open);
            void load();
          }}
        >
          {t("ai.models.choose")}
        </Button>
      </HStack>
      {open && (
        <Stack gap="2" borderWidth="1px" rounded="md" p="2">
          <HStack>
            <Input size="sm" autoFocus placeholder={t("ai.models.search")} aria-label={t("ai.models.search")} value={query} onChange={(e) => setQuery(e.target.value)} />
            <Button size="sm" variant="ghost" aria-label={t("ai.models.refresh")} title={t("ai.models.refresh")} onClick={() => void load(true)}>
              <RefreshCw size={14} />
            </Button>
          </HStack>
          {loading && (
            <HStack>
              <Spinner size="sm" />
              <Text fontSize="sm">{t("ai.models.loading")}</Text>
            </HStack>
          )}
          {error && (
            <Text fontSize="sm" color="fg.error">
              {t("ai.models.error", { error })}
            </Text>
          )}
          <Stack gap="0" maxH="260px" overflowY="auto" role="listbox" aria-label={label}>
            {globalLabel && (
              <Button variant="ghost" size="sm" justifyContent="flex-start" role="option" aria-selected={value === ""} onClick={() => choose("")}>
                {globalLabel}
              </Button>
            )}
            {matches.slice(0, MAX_SHOWN).map((m) => (
              <Button
                key={m.id}
                variant={m.id === value ? "subtle" : "ghost"}
                size="sm"
                h="auto"
                py="1"
                justifyContent="flex-start"
                role="option"
                aria-selected={m.id === value}
                onClick={() => choose(m.id)}
              >
                <Box textAlign="start" minW="0">
                  <Text truncate>
                    {m.name}{" "}
                    <Text as="span" color="fg.muted">
                      {m.id}
                    </Text>
                  </Text>
                  <ModelFacts m={m} />
                </Box>
              </Button>
            ))}
            {models && matches.length === 0 && (
              <Text fontSize="sm" color="fg.muted" p="2">
                {t("ai.models.noMatch")}
              </Text>
            )}
          </Stack>
        </Stack>
      )}
    </Stack>
  );
}
