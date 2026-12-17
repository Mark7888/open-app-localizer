import { Collapsible, Field, Heading, HStack, Input, Stack, Text } from "@chakra-ui/react";
import { ChevronDown, ChevronRight } from "lucide-react";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { AIConfig, AIRole } from "../../api";
import { useAppStore } from "../../stores/appStore";
import { AdvancedFields } from "./AdvancedFields";
import { noAdvanced } from "./advanced";
import { ApiKeyField } from "./ApiKeyField";
import { ModelPicker } from "./ModelPicker";

/** A collapsible "Advanced" section. */
export function AdvancedToggle({ children, label }: { children: ReactNode; label?: string }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  return (
    <Collapsible.Root open={open} onOpenChange={(e) => setOpen(e.open)}>
      <Collapsible.Trigger asChild>
        <HStack as="button" gap="1" fontSize="sm" color="fg.muted" cursor="pointer">
          {open ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
          {label ?? t("ai.settings.advanced")}
        </HStack>
      </Collapsible.Trigger>
      <Collapsible.Content>
        <Stack pt="3">{children}</Stack>
      </Collapsible.Content>
    </Collapsible.Root>
  );
}

/** A role's model and Advanced options. */
function RoleFields({ title, help, role, onChange }: { title: string; help: string; role: AIRole; onChange: (r: AIRole) => void }) {
  return (
    <Stack gap="2" borderWidth="1px" rounded="md" p="3">
      <Heading size="sm" as="h3">
        {title}
      </Heading>
      <Text fontSize="sm" color="fg.muted">
        {help}
      </Text>
      <ModelPicker label={title} value={role.model ?? ""} onChange={(model) => onChange({ ...role, model } as AIRole)} />
      <AdvancedToggle>
        <AdvancedFields value={role.advanced ?? noAdvanced()} onChange={(advanced) => onChange({ ...role, advanced } as AIRole)} />
      </AdvancedToggle>
    </Stack>
  );
}

/** A max-rounds field that saves on blur. */
export function RoundsField({ value, placeholder, onCommit }: { value: number | undefined; placeholder?: string; onCommit: (n: number) => void }) {
  const { t } = useTranslation();
  const [text, setText] = useState(value ? String(value) : "");
  return (
    <Field.Root maxW="xs">
      <Field.Label>{t("ai.settings.maxRounds")}</Field.Label>
      <Input
        size="sm"
        type="number"
        min={1}
        max={10}
        placeholder={placeholder}
        value={text}
        onChange={(e) => setText(e.target.value)}
        onBlur={() => onCommit(Math.max(0, Math.min(10, Math.round(Number(text) || 0))))}
      />
      <Field.HelperText>{t("ai.settings.maxRoundsHelp")}</Field.HelperText>
    </Field.Root>
  );
}

/** Settings → AI (SPEC §18.1): the key, the default models with Advanced options, and the default max rounds. */
export function AISettings() {
  const { t } = useTranslation();
  const ai = useAppStore((s) => s.settings?.ai);
  const save = useAppStore((s) => s.saveSettings);
  if (!ai) return null;
  const set = (patch: Partial<AIConfig>) => void save({ ai: { ...ai, ...patch } as AIConfig });
  return (
    <Stack gap="4" as="section">
      <Heading size="lg" as="h2">
        {t("ai.settings.title")}
      </Heading>
      <Text fontSize="sm" color="fg.muted">
        {t("ai.key.intro")}
      </Text>
      <ApiKeyField />
      <RoleFields title={t("ai.settings.translator")} help={t("ai.settings.translatorHelp")} role={ai.translator} onChange={(translator) => set({ translator })} />
      <RoleFields title={t("ai.settings.reviewer")} help={t("ai.settings.reviewerHelp")} role={ai.reviewer} onChange={(reviewer) => set({ reviewer })} />
      <RoundsField value={ai.maxRounds} onCommit={(maxRounds) => set({ maxRounds: maxRounds || 3 })} />
    </Stack>
  );
}
