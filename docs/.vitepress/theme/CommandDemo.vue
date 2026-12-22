<script setup lang="ts">
import { computed, reactive, ref } from 'vue'

type Option = {
  name: string
  type: 'boolean' | 'value'
  default?: string | boolean
  sample?: string
  description: string
  repeatable?: boolean
}

const props = withDefaults(defineProps<{
  command: string
  options?: Option[]
  preview?: string
  jsonPreview?: string
}>(), {
  options: () => [],
  preview: '✓ Command preview ready. This is a local simulation; no command is executed.',
  jsonPreview: '{\n  "status": "preview",\n  "message": "This is a local simulation; no command is executed."\n}',
})

const values = reactive<Record<string, string | boolean>>({})
for (const option of props.options) {
  values[option.name] = option.type === 'boolean'
    ? Boolean(option.default ?? false)
    : String(option.sample ?? '')
}
const copied = ref(false)
const jsonMode = computed({
  get: () => Boolean(values['--json']),
  set: (enabled: boolean) => { values['--json'] = enabled },
})

const commandLine = computed(() => {
  const parts = ['fe', props.command]
  for (const option of props.options) {
    const value = values[option.name]
    if (option.type === 'boolean') {
      if (value) parts.push(option.name)
    } else if (String(value).trim()) {
      const samples = option.repeatable
        ? String(value).split(',').map((item) => item.trim()).filter(Boolean)
        : [String(value).trim()]
      for (const sample of samples) parts.push(option.name, shellQuote(sample))
    }
  }
  return parts.join(' ')
})

const previewText = computed(() => {
  const prompt = `$ ${commandLine.value}\n`
  return prompt + (jsonMode.value ? props.jsonPreview : props.preview)
})
function placeholderFor(option: Option) {
  if (option.repeatable) return 'value1, value2'
  if (option.default === '""') return 'Enter a value'
  return String(option.default ?? 'Enter a value')
}

function shellQuote(value: string) {
  return /^[\w./:@+-]+$/.test(value) ? value : `'${value.replaceAll("'", "'\\''")}'`
}
async function copyCommand() {
  try {
    await navigator.clipboard.writeText(commandLine.value)
    copied.value = true
    window.setTimeout(() => { copied.value = false }, 1600)
  } catch {
    copied.value = false
  }
}
</script>

<template>
  <section class="command-demo" aria-label="Interactive command builder">
    <p class="command-demo__eyebrow">Try the command · local preview only</p>
    <div v-if="options.length" class="command-demo__options">
      <div v-for="option in options" :key="option.name" class="command-demo__option">
        <label v-if="option.type === 'value'" :for="`demo-${command.replaceAll(' ', '-')}-${option.name.replaceAll('-', '')}`">{{ option.name }}</label>
        <label v-else class="command-demo__toggle">
          <input v-model="values[option.name]" type="checkbox">
          <span>{{ option.name }}</span>
        </label>
        <input
          v-if="option.type === 'value'"
          :id="`demo-${command.replaceAll(' ', '-')}-${option.name.replaceAll('-', '')}`"
          v-model="values[option.name]"
          type="text"
          :placeholder="placeholderFor(option)"
          :aria-label="`${option.name} value`"
        >
        <small>{{ option.description }}<template v-if="option.repeatable"> · Separate repeated values with commas.</template><template v-if="option.default !== undefined"> · Default: {{ option.default }}</template></small>
      </div>
    </div>
    <div class="command-demo__command">
      <code aria-live="polite">{{ commandLine }}</code>
      <button class="command-demo__copy" type="button" @click="copyCommand">{{ copied ? 'Copied' : 'Copy command' }}</button>
    </div>
    <div class="command-demo__preview-head">
      <span>Simulated terminal output</span>
      <label v-if="options.some((option) => option.name === '--json')" class="command-demo__toggle">
        <input v-model="jsonMode" type="checkbox">
        <span>JSON view</span>
      </label>
    </div>
    <pre class="command-demo__preview" aria-live="polite">{{ previewText }}</pre>
    <p class="command-demo__hint">The demo only builds a command string. It never runs Fe or contacts a service.</p>
  </section>
</template>
