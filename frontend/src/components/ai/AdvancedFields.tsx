import { Checkbox, Field, HStack, Input, NativeSelect, SimpleGrid, Stack } from "@chakra-ui/react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { AIAdvanced } from "../../api";

const efforts = ["none", "minimal", "low", "medium", "high"] as const;
const sorts = ["price", "throughput", "latency"] as const;

/** A number field that reports on blur, so typing is not saved key by key. */
function NumberField({ label, value, step, placeholder, onCommit }: { label: string; value: number | undefined; step: string; placeholder?: string; onCommit: (v: number | undefined) => void }) {
  const { t } = useTranslation();
  const [text, setText] = useState(value === undefined ? "" : String(value));
  return (
    <Field.Root>
      <Field.Label>{label}</Field.Label>
      <Input
        size="sm"
        type="number"
        step={step}
        placeholder={placeholder ?? t("ai.settings.modelDefault")}
        value={text}
        onChange={(e) => setText(e.target.value)}
        onBlur={() => {
          const n = text.trim() === "" ? undefined : Number(text);
          onCommit(n === undefined || Number.isNaN(n) ? undefined : n);
        }}
      />
    </Field.Root>
  );
}

/** A role's Advanced options (SPEC §14.2): temperature, max tokens, reasoning effort, provider routing. */
export function AdvancedFields({ value, onChange }: { value: AIAdvanced; onChange: (a: AIAdvanced) => void }) {
  const { t } = useTranslation();
  const provider = value.provider ?? {};
  const [order, setOrder] = useState((provider.order ?? []).join(", "));
  const set = (patch: Partial<AIAdvanced>) => onChange({ ...value, ...patch } as AIAdvanced);
  const setProvider = (patch: Partial<AIAdvanced["provider"]>) => set({ provider: { ...provider, ...patch } as AIAdvanced["provider"] });
  return (
    <Stack gap="3">
      <SimpleGrid columns={{ base: 1, md: 3 }} gap="3">
        <NumberField label={t("ai.settings.temperature")} value={value.temperature} step="0.1" onCommit={(temperature) => set({ temperature })} />
        <NumberField label={t("ai.settings.maxTokens")} value={value.maxTokens} step="1" placeholder={t("ai.settings.maxTokensDefault")} onCommit={(maxTokens) => set({ maxTokens })} />
        <Field.Root>
          <Field.Label>{t("ai.settings.reasoning")}</Field.Label>
          <NativeSelect.Root size="sm">
            <NativeSelect.Field value={value.reasoningEffort ?? ""} onChange={(e) => set({ reasoningEffort: e.target.value || undefined })}>
              <option value="">{t("ai.settings.modelDefault")}</option>
              {efforts.map((x) => (
                <option key={x} value={x}>
                  {t(`ai.settings.effort.${x}`)}
                </option>
              ))}
            </NativeSelect.Field>
            <NativeSelect.Indicator />
          </NativeSelect.Root>
          <Field.HelperText>{t("ai.settings.reasoningHelp")}</Field.HelperText>
        </Field.Root>
      </SimpleGrid>
      <Field.Root>
        <Field.Label>{t("ai.settings.providerOrder")}</Field.Label>
        <Input
          size="sm"
          value={order}
          onChange={(e) => setOrder(e.target.value)}
          onBlur={() => setProvider({ order: order.split(",").map((s) => s.trim()).filter(Boolean) })}
        />
        <Field.HelperText>{t("ai.settings.providerOrderHelp")}</Field.HelperText>
      </Field.Root>
      <HStack gap="6" wrap="wrap" align="flex-end">
        <Field.Root w="auto">
          <Field.Label>{t("ai.settings.sort")}</Field.Label>
          <NativeSelect.Root size="sm" minW="40">
            <NativeSelect.Field value={provider.sort ?? ""} onChange={(e) => setProvider({ sort: e.target.value || undefined })}>
              <option value="">{t("ai.settings.modelDefault")}</option>
              {sorts.map((x) => (
                <option key={x} value={x}>
                  {t(`ai.settings.sortOptions.${x}`)}
                </option>
              ))}
            </NativeSelect.Field>
            <NativeSelect.Indicator />
          </NativeSelect.Root>
        </Field.Root>
        <Checkbox.Root
          checked={provider.allowFallbacks !== false}
          onCheckedChange={(e) => setProvider({ allowFallbacks: e.checked === true ? undefined : false })}
        >
          <Checkbox.HiddenInput />
          <Checkbox.Control />
          <Checkbox.Label>{t("ai.settings.fallbacks")}</Checkbox.Label>
        </Checkbox.Root>
        <Checkbox.Root checked={!!provider.denyDataCollection} onCheckedChange={(e) => setProvider({ denyDataCollection: e.checked === true })}>
          <Checkbox.HiddenInput />
          <Checkbox.Control />
          <Checkbox.Label>{t("ai.settings.denyData")}</Checkbox.Label>
        </Checkbox.Root>
      </HStack>
    </Stack>
  );
}
