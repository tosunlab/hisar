<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { api, getErrorMessage } from "../api";
import AppIcon from "./AppIcon.vue";
import StrengthMeter from "./StrengthMeter.vue";

withDefaults(defineProps<{ presentation?: "editor" | "standalone" }>(), { presentation: "editor" });
const emit = defineEmits<{ use: [password: string]; copy: [password: string]; close: [] }>();

type GeneratorKind = "password" | "passphrase";

const allKindOption: { id: GeneratorKind; label: string }[] = [
  { id: "password", label: "Password" },
  { id: "passphrase", label: "Passphrase" },
];
// The separators the app accepts (item.PassphraseSeparators), the default first.
const allSeparatorOption = [
  { id: "-", label: "Hyphen (-)" },
  { id: ".", label: "Period (.)" },
  { id: "_", label: "Underscore (_)" },
  { id: " ", label: "Space" },
  { id: ",", label: "Comma (,)" },
  { id: "digit", label: "Random digit" },
];

const kind = ref<GeneratorKind>("password");
const length = ref(24);
const includeDigits = ref(true);
const includeSymbols = ref(true);
const wordCount = ref(5);
const separator = ref("-");
const isCapitalized = ref(false);
const includeNumber = ref(false);
const generatedPassword = ref("");
const entropyBits = ref(0);
const errorMessage = ref("");

const entropyText = computed(() => (kind.value === "passphrase" && entropyBits.value > 0 ? `${Math.floor(entropyBits.value)} bits of entropy` : ""));

async function generatePassword(): Promise<void> {
  try {
    if (kind.value === "passphrase") {
      const generated = await api.generatePassphrase({
        words: wordCount.value,
        separator: separator.value,
        capitalize: isCapitalized.value,
        number: includeNumber.value,
      });
      generatedPassword.value = generated.passphrase;
      entropyBits.value = generated.entropyBits;
    } else {
      generatedPassword.value = await api.generatePassword({
        length: length.value,
        digits: includeDigits.value,
        symbols: includeSymbols.value,
      });
    }
    errorMessage.value = "";
  } catch (error) {
    errorMessage.value = getErrorMessage(error);
  }
}

function moveKind(event: KeyboardEvent): void {
  const radios = [...(event.currentTarget as HTMLElement).querySelectorAll<HTMLButtonElement>('[role="radio"]')];
  const index = radios.indexOf(document.activeElement as HTMLButtonElement);
  const direction = event.key === "ArrowRight" || event.key === "ArrowDown" ? 1 : -1;
  const next = radios[(index + direction + radios.length) % radios.length]!;
  next.click();
  next.focus();
}

onMounted(generatePassword);
watch([kind, length, includeDigits, includeSymbols, wordCount, separator, isCapitalized, includeNumber], generatePassword);
</script>

<template>
  <div class="generator" :class="{ standalone: presentation === 'standalone' }">
    <div class="segmented kind" role="radiogroup" aria-label="Generate" @keydown.right.prevent="moveKind" @keydown.left.prevent="moveKind" @keydown.up.prevent="moveKind" @keydown.down.prevent="moveKind">
      <button
        v-for="option in allKindOption"
        :key="option.id"
        type="button"
        role="radio"
        :aria-checked="kind === option.id"
        :tabindex="kind === option.id ? 0 : -1"
        :data-testid="`generator-kind-${option.id}`"
        @click="kind = option.id"
      >
        {{ option.label }}
      </button>
    </div>
    <div class="generated-row">
      <p class="generated monospace" data-testid="generated-password">{{ generatedPassword }}</p>
      <button type="button" class="ghost" :class="{ 'icon-button': presentation === 'editor' }" aria-label="Regenerate" title="Regenerate" @click="generatePassword">
        <AppIcon name="refresh" />
        <span v-if="presentation === 'standalone'">Regenerate</span>
      </button>
    </div>
    <StrengthMeter :password="generatedPassword" />
    <p v-if="entropyText" class="entropy muted" data-testid="generated-entropy">{{ entropyText }}</p>
    <p v-if="errorMessage" class="error">{{ errorMessage }}</p>
    <div v-if="kind === 'password'" class="options">
      <label class="length">
        <span>Length</span>
        <input v-model.number="length" name="length" type="range" min="8" max="64" />
        <span class="length-value">{{ length }}</span>
      </label>
      <label class="toggle"><input v-model="includeDigits" name="digits" type="checkbox" /> <span>Digits</span></label>
      <label class="toggle"><input v-model="includeSymbols" name="symbols" type="checkbox" /> <span>Symbols</span></label>
    </div>
    <template v-else>
      <div class="options">
        <label class="length">
          <span>Words</span>
          <input v-model.number="wordCount" name="words" type="range" min="3" max="20" />
          <span class="length-value">{{ wordCount }}</span>
        </label>
        <label class="separator">
          <span>Separator</span>
          <select v-model="separator" name="separator">
            <option v-for="option in allSeparatorOption" :key="option.id" :value="option.id">{{ option.label }}</option>
          </select>
        </label>
      </div>
      <div class="options">
        <label class="toggle"><input v-model="isCapitalized" name="capitalize" type="checkbox" /> <span>Capitalize</span></label>
        <label class="toggle"><input v-model="includeNumber" name="number" type="checkbox" /> <span>Number</span></label>
      </div>
    </template>
    <div class="row actions">
      <div class="spacer"></div>
      <button type="button" class="ghost" @click="emit('close')">{{ presentation === "standalone" ? "Close" : "Cancel" }}</button>
      <button v-if="presentation === 'standalone'" type="button" class="primary" :disabled="!generatedPassword" @click="emit('copy', generatedPassword)">
        <AppIcon name="copy" /> Copy
      </button>
      <button v-else type="button" class="primary" :disabled="!generatedPassword" @click="emit('use', generatedPassword)">
        <AppIcon name="check" /> {{ kind === "passphrase" ? "Use passphrase" : "Use password" }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.generator {
  margin: -4px 0 16px;
  padding: 14px;
  border: 1px solid var(--color-border-strong);
  border-radius: var(--radius);
  background: var(--color-surface);
}

.generator.standalone {
  margin: 0;
}

.segmented {
  display: inline-flex;
  margin-bottom: 12px;
  padding: 2px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  background: var(--color-surface-raised);
}

.segmented button {
  min-width: 64px;
  padding: 4px 12px;
  border: none;
  border-radius: var(--radius-small);
  background: transparent;
  color: var(--color-text-secondary);
}

.segmented button:hover:not([aria-checked="true"]) {
  background: var(--color-hover);
  color: var(--color-text);
}

.segmented button[aria-checked="true"] {
  background: var(--color-surface);
  box-shadow: 0 1px 2px var(--color-shadow), inset 0 0 0 1px var(--color-border-strong);
  color: var(--color-text);
  font-weight: 600;
}

.entropy {
  margin: 6px 0 0;
  font-size: var(--font-size-12);
}

.separator {
  display: flex;
  align-items: center;
  gap: 8px;
}

.separator span {
  margin: 0;
}

.generated-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.generated {
  flex: 1;
  margin: 0;
  font-size: var(--font-size-15);
  overflow-wrap: anywhere;
  user-select: text;
  -webkit-user-select: text;
}

.options {
  display: flex;
  align-items: center;
  gap: 18px;
  margin-top: 14px;
}

.options label {
  margin: 0;
}

.length {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 10px;
}

.length span:first-child {
  margin: 0;
}

.length-value {
  min-width: 22px;
  font-variant-numeric: tabular-nums;
}

.toggle {
  display: flex;
  align-items: center;
  gap: 6px;
}

.toggle span {
  margin: 0;
  font-size: var(--font-size-12);
  font-weight: 400;
  color: var(--color-text-secondary);
}

.actions {
  margin-top: 12px;
}
</style>
