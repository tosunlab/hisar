<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import type { GeneratedPassphrase, PassphraseSeparator } from "../../shared/protocol";
import { closePopup, describeError, sendToBackground } from "../api";
import { writeToClipboard } from "../clipboard";
import AppIcon from "./AppIcon.vue";

// canGeneratePassphrase: the app generates passphrases (featurePassphrases); an older one makes only passwords.
const props = defineProps<{ tabId: number | undefined; canGeneratePassphrase?: boolean }>();
const emit = defineEmits<{ notice: [message: string] }>();

type GeneratorKind = "password" | "passphrase";

const allKindOption: { id: GeneratorKind; label: string }[] = [
  { id: "password", label: "Password" },
  { id: "passphrase", label: "Passphrase" },
];
// The separators the app accepts, the default first.
const allSeparatorOption: { id: PassphraseSeparator; label: string }[] = [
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
const separator = ref<PassphraseSeparator>("-");
const isCapitalized = ref(false);
const includeNumber = ref(false);
const generatedPassword = ref("");
const entropyBits = ref(0);
const errorMessage = ref("");

const isPassphrase = computed(() => kind.value === "passphrase" && props.canGeneratePassphrase === true);

async function generatePassword(): Promise<void> {
  try {
    if (isPassphrase.value) {
      const generated = await sendToBackground<GeneratedPassphrase>({
        type: "popup.generatePassphrase",
        options: { words: wordCount.value, separator: separator.value, capitalize: isCapitalized.value, number: includeNumber.value },
      });
      generatedPassword.value = generated.passphrase;
      entropyBits.value = generated.entropyBits;
    } else {
      generatedPassword.value = await sendToBackground<string>({
        type: "popup.generatePassword",
        options: { length: length.value, digits: includeDigits.value, symbols: includeSymbols.value },
      });
    }
    errorMessage.value = "";
  } catch (error) {
    errorMessage.value = describeError(error);
  }
}

async function copyPassword(): Promise<void> {
  try {
    await writeToClipboard(generatedPassword.value);
    emit("notice", isPassphrase.value ? "Passphrase copied" : "Password copied");
  } catch (error) {
    errorMessage.value = describeError(error);
  }
}

async function fillPassword(): Promise<void> {
  if (props.tabId === undefined) return;
  try {
    await sendToBackground({ type: "popup.fillPassword", tabId: props.tabId, password: generatedPassword.value });
    closePopup();
  } catch (error) {
    errorMessage.value = describeError(error);
  }
}

onMounted(generatePassword);
watch([kind, length, includeDigits, includeSymbols, wordCount, separator, isCapitalized, includeNumber], generatePassword);
</script>

<template>
  <div class="generator" data-testid="generator">
    <div v-if="canGeneratePassphrase" class="kinds" role="tablist" aria-label="Generate">
      <button
        v-for="option in allKindOption"
        :key="option.id"
        type="button"
        role="tab"
        class="kind"
        :class="{ active: kind === option.id }"
        :aria-selected="kind === option.id"
        :data-testid="`generator-kind-${option.id}`"
        @click="kind = option.id"
      >
        {{ option.label }}
      </button>
    </div>
    <div class="generated-row">
      <p class="generated monospace" data-testid="generated-password">{{ generatedPassword }}</p>
      <button type="button" class="ghost icon-button" aria-label="Regenerate" title="Regenerate" @click="generatePassword">
        <AppIcon name="refresh" />
      </button>
    </div>
    <p v-if="isPassphrase && entropyBits > 0" class="entropy muted" data-testid="generated-entropy">{{ Math.floor(entropyBits) }} bits of entropy</p>
    <p v-if="errorMessage" class="error">{{ errorMessage }}</p>
    <template v-if="isPassphrase">
      <label class="length">
        <span>Words</span>
        <input v-model.number="wordCount" name="words" type="range" min="3" max="20" data-testid="words" />
        <span class="length-value">{{ wordCount }}</span>
      </label>
      <label class="separator">
        <span>Separator</span>
        <select v-model="separator" name="separator" data-testid="separator">
          <option v-for="option in allSeparatorOption" :key="option.id" :value="option.id">{{ option.label }}</option>
        </select>
      </label>
      <div class="toggles">
        <label class="toggle"><input v-model="isCapitalized" name="capitalize" type="checkbox" /> <span>Capitalize</span></label>
        <label class="toggle"><input v-model="includeNumber" name="number" type="checkbox" /> <span>Number</span></label>
      </div>
    </template>
    <template v-else>
      <label class="length">
        <span>Length</span>
        <input v-model.number="length" name="length" type="range" min="12" max="64" data-testid="length" />
        <span class="length-value">{{ length }}</span>
      </label>
      <div class="toggles">
        <label class="toggle"><input v-model="includeDigits" name="digits" type="checkbox" /> <span>Digits</span></label>
        <label class="toggle"><input v-model="includeSymbols" name="symbols" type="checkbox" /> <span>Symbols</span></label>
      </div>
    </template>
    <div class="row actions">
      <button type="button" class="full-width" :disabled="!generatedPassword" data-testid="copy-generated" @click="copyPassword">
        <AppIcon name="copy" /> Copy
      </button>
      <button
        type="button"
        class="primary full-width"
        :disabled="!generatedPassword || tabId === undefined"
        title="Fill into the focused field on the page"
        data-testid="fill-generated"
        @click="fillPassword"
      >
        <AppIcon name="fill" /> Fill field
      </button>
    </div>
  </div>
</template>

<style scoped>
.kinds {
  display: flex;
  gap: 4px;
  margin-bottom: 10px;
}

.kind {
  flex: none;
  padding: 3px 10px;
  border-radius: 12px;
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 12px;
}

.kind.active {
  border-color: var(--color-primary);
  background: var(--color-primary);
  color: var(--color-primary-text);
}

.entropy {
  margin: 6px 0 0;
  font-size: 12px;
}

.separator {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 0 0 10px;
  font-size: 12px;
  color: var(--color-text-secondary);
}

.separator select {
  flex: 1;
}

.generated-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border: 1px solid var(--color-border-strong);
  border-radius: var(--radius);
  background: var(--color-surface);
}

.generated {
  flex: 1;
  min-height: 22px;
  margin: 0;
  font-size: 14px;
  overflow-wrap: anywhere;
  user-select: text;
}

.generator > .error {
  margin-top: 10px;
}

.length {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 14px 0 10px;
  font-size: 12px;
  color: var(--color-text-secondary);
}

.length input {
  flex: 1;
}

.length-value {
  min-width: 22px;
  font-variant-numeric: tabular-nums;
  color: var(--color-text);
}

.toggles {
  display: flex;
  gap: 18px;
}

.toggle {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
}

.actions {
  margin-top: 14px;
}
</style>
