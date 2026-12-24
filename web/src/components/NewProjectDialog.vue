<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import {
  PhArrowCounterClockwise,
  PhCheck,
  PhFlask,
  PhFolderOpen,
  PhSparkle,
  PhX,
} from '@phosphor-icons/vue'
import {
  createProject,
  loadDemoDataset,
  restoreDemoWorkspace,
  workspace,
} from '../store/workspace'

const props = defineProps({ open: { type: Boolean, default: false } })
const emit = defineEmits(['update:open'])

const dialogRef = ref()
const nameInput = ref()
const pathTouched = ref(false)
const error = ref('')
let previousFocus = null

const form = reactive({
  name: '',
  path: '',
  species: 'Glycine max',
  polarity: 'negative',
  description: '',
  seedDemo: false,
})

const slug = computed(() =>
  form.name
    .trim()
    .toLowerCase()
    .replace(/¹²c|c12/g, 'c12')
    .replace(/¹³c|c13/g, 'c13')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 48) || 'new-project',
)
const suggestedPath = computed(() => `~/IsoMetAtlas/projects/${slug.value}`)
const canSubmit = computed(() => form.name.trim().length > 0 && form.path.trim().length > 0)

watch(
  () => props.open,
  async (open) => {
    if (typeof document === 'undefined') return
    if (open) {
      previousFocus = document.activeElement
      form.name = ''
      form.path = ''
      form.species = 'Glycine max'
      form.polarity = 'negative'
      form.description = ''
      form.seedDemo = false
      pathTouched.value = false
      error.value = ''
      document.body.style.overflow = 'hidden'
      await nextTick()
      nameInput.value?.focus()
    } else {
      document.body.style.overflow = ''
      if (previousFocus && typeof previousFocus.focus === 'function') previousFocus.focus()
    }
  },
)

watch(
  () => form.name,
  () => {
    if (!pathTouched.value) form.path = suggestedPath.value
  },
)

function close() {
  emit('update:open', false)
}

function onBackdrop(event) {
  if (event.target === event.currentTarget) close()
}

function submit() {
  if (!canSubmit.value) {
    error.value = 'Add a project name and a working directory before creating the project.'
    nameInput.value?.focus()
    return
  }
  if (form.path.trim().length < 3) {
    error.value = 'Working directory path looks too short. Use an absolute or ~/ path.'
    return
  }
  const seed = form.seedDemo
  createProject({
    name: form.name.trim(),
    path: form.path.trim(),
    species: form.species.trim() || 'Glycine max',
    description: form.description.trim(),
    polarity: form.polarity,
  })
  if (seed) loadDemoDataset()
  close()
}

function restoreDemo() {
  if (typeof window !== 'undefined' && !window.confirm('Restore the real reference workspace? Your current local draft will be replaced.')) return
  restoreDemoWorkspace()
  close()
}

function onKeydown(event) {
  if (!props.open) return
  if (event.key === 'Escape') {
    event.preventDefault()
    close()
    return
  }
  if (event.key !== 'Tab' || !dialogRef.value) return
  const nodes = Array.from(
    dialogRef.value.querySelectorAll(
      'button:not([disabled]), input:not([disabled]), textarea:not([disabled]), select:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])',
    ),
  ).filter((el) => el.offsetParent !== null)
  if (!nodes.length) return
  const first = nodes[0]
  const last = nodes[nodes.length - 1]
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    last.focus()
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    first.focus()
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
  if (typeof document !== 'undefined') document.body.style.overflow = ''
})
</script>

<template>
  <Teleport to="body">
    <Transition name="dialog">
      <div v-if="open" class="overlay-backdrop new-project-backdrop" @mousedown="onBackdrop">
        <section
          ref="dialogRef"
          class="dialog-card new-project-dialog"
          role="dialog"
          aria-modal="true"
          aria-labelledby="new-project-title"
          aria-describedby="new-project-desc"
        >
          <header class="dialog-head">
            <div class="dialog-title-row">
              <span class="dialog-glyph" aria-hidden="true"><PhFlask :size="20" weight="duotone" /></span>
              <div>
                <p class="dialog-eyebrow">New analysis workspace</p>
                <h2 id="new-project-title">Start a new project</h2>
              </div>
            </div>
            <button class="dialog-close" type="button" aria-label="Close new project dialog" @click="close">
              <PhX :size="17" weight="bold" aria-hidden="true" />
            </button>
          </header>
          <p id="new-project-desc" class="dialog-desc">
            A project keeps its own working directory, raw inputs, parameters, step runs and exports together on this machine. You will load data step by step after creating it.
          </p>

          <form class="dialog-form" @submit.prevent="submit">
            <label class="form-field">
              <span class="form-label">Project name <em>required</em></span>
              <input ref="nameInput" v-model="form.name" class="form-input" type="text" placeholder="e.g. Soybean ¹³C pilot" autocomplete="off" />
            </label>

            <label class="form-field">
              <span class="form-label">Working directory <em>required</em></span>
              <span class="form-input-icon">
                <PhFolderOpen :size="15" aria-hidden="true" />
                <input
                  v-model="form.path"
                  class="form-input is-mono"
                  type="text"
                  spellcheck="false"
                  placeholder="~/IsoMetAtlas/projects/…"
                  autocomplete="off"
                  @input="pathTouched = true"
                />
              </span>
              <span class="form-hint">Runs, parameter manifest, logs and exports are written to this local folder. A timestamped run subfolder is added automatically.</span>
            </label>

            <div class="form-grid-2">
              <label class="form-field">
                <span class="form-label">Study organism</span>
                <input v-model="form.species" class="form-input" type="text" placeholder="Glycine max" autocomplete="off" />
              </label>
              <div class="form-field">
                <span class="form-label">Ionisation polarity</span>
                <div class="form-segmented" role="group" aria-label="Ionisation polarity">
                  <button type="button" :class="{ 'is-active': form.polarity === 'negative' }" @click="form.polarity = 'negative'">Negative</button>
                  <button type="button" :class="{ 'is-active': form.polarity === 'positive' }" @click="form.polarity = 'positive'">Positive</button>
                </div>
              </div>
            </div>

            <label class="form-field">
              <span class="form-label">Study note <em>optional</em></span>
              <textarea v-model="form.description" class="form-input form-textarea" rows="2" placeholder="e.g. Paired 12C / 13C leaf, stem and root labeling; 7 pooled QC injections."></textarea>
            </label>

            <button
              class="seed-option"
              :class="{ 'is-on': form.seedDemo }"
              type="button"
              role="checkbox"
              :aria-checked="form.seedDemo"
              @click="form.seedDemo = !form.seedDemo"
            >
              <span class="seed-check" aria-hidden="true"><PhCheck v-if="form.seedDemo" :size="13" weight="bold" /></span>
              <span class="seed-copy">
                <strong><PhSparkle :size="13" weight="fill" aria-hidden="true" /> Preload the real 4-run reference dataset</strong>
                <small>Start with the real legacy 4-run negative-mode subset loaded for validation. You can add local files, but stored results remain the reference evidence.</small>
              </span>
            </button>

            <p v-if="error" class="form-error" role="alert">{{ error }}</p>

            <footer class="dialog-actions">
              <button class="restore-link" type="button" @click="restoreDemo">
                <PhArrowCounterClockwise :size="13" weight="bold" aria-hidden="true" />
                Restore real reference workspace
              </button>
              <div class="dialog-action-buttons">
                <button class="btn btn-ghost" type="button" @click="close">Cancel</button>
                <button class="btn btn-primary" type="submit" :disabled="!canSubmit">
                  Create project
                </button>
              </div>
            </footer>
          </form>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.new-project-dialog {
  width: min(600px, 100%);
  padding: 0;
  background: var(--surface);
}

.dialog-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 21px 24px 0;
}

.dialog-title-row {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.dialog-glyph {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 42px;
  height: 42px;
  border: 1px solid rgba(37, 99, 235, 0.2);
  border-radius: 13px;
  background: linear-gradient(145deg, var(--teal-wash), var(--teal-soft));
  color: var(--teal-deep);
}

.dialog-eyebrow {
  color: var(--teal-deep);
  font-size: 9.5px;
  font-weight: 760;
  letter-spacing: 0.11em;
  text-transform: uppercase;
}

.dialog-head h2 {
  margin-top: 3px;
  color: var(--ink-strong);
  font-size: 23px;
  font-weight: 690;
  letter-spacing: -0.04em;
  line-height: 1.18;
}

.dialog-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 33px;
  height: 33px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--surface);
  color: var(--ink-soft);
  transition:
    background-color 140ms ease,
    color 140ms ease;
}

.dialog-close:hover {
  background: var(--surface-muted);
  color: var(--ink);
}

.dialog-desc {
  margin: 12px 24px 0;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.65;
}

.dialog-form {
  display: flex;
  flex-direction: column;
  gap: 13px;
  padding: 17px 24px 20px;
}

.form-field {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
}

.form-label {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  color: var(--ink-soft);
  font-size: 11px;
  font-weight: 680;
}

.form-label em {
  color: var(--faint);
  font-size: 9.5px;
  font-style: normal;
  font-weight: 500;
}

.form-input {
  width: 100%;
  min-height: 38px;
  border: 1px solid var(--line-strong);
  border-radius: 10px;
  background: #ffffff;
  color: var(--ink);
  padding: 8px 11px;
  font-size: 12.5px;
  line-height: 1.4;
  transition:
    border-color 140ms ease,
    box-shadow 140ms ease;
}

.form-input:hover {
  border-color: #cbd5e1;
}

.form-input:focus {
  outline: none;
  border-color: var(--teal);
  box-shadow: 0 0 0 3px rgba(37, 99, 235, 0.13);
}

.form-input.is-mono {
  font-family: var(--font-mono);
  font-size: 11px;
  letter-spacing: -0.02em;
}

.form-textarea {
  min-height: 66px;
  resize: vertical;
  line-height: 1.55;
}

.form-input-icon {
  position: relative;
}

.form-input-icon > svg {
  position: absolute;
  left: 11px;
  top: 50%;
  transform: translateY(-50%);
  color: var(--muted);
  pointer-events: none;
}

.form-input-icon .form-input {
  padding-left: 33px;
}

.form-hint {
  color: var(--faint);
  font-size: 10px;
  line-height: 1.5;
}

.form-grid-2 {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
  align-items: end;
}

.form-segmented {
  display: flex;
  gap: 2px;
  padding: 3px;
  min-height: 38px;
  border: 1px solid var(--line-strong);
  border-radius: 10px;
  background: var(--surface-sunken);
}

.form-segmented button {
  flex: 1;
  border-radius: 7px;
  color: var(--muted);
  font-size: 11px;
  font-weight: 650;
}

.form-segmented button.is-active {
  background: var(--surface);
  color: var(--ink);
  box-shadow: 0 1px 3px rgba(15, 27, 51, 0.12);
}

.seed-option {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  width: 100%;
  border: 1px solid var(--line);
  border-radius: 11px;
  background: var(--surface-muted);
  padding: 10px 11px;
  text-align: left;
  transition:
    border-color 140ms ease,
    background-color 140ms ease;
}

.seed-option:hover {
  border-color: var(--line-strong);
}

.seed-option.is-on {
  border-color: rgba(37, 99, 235, 0.32);
  background: var(--teal-wash);
}

.seed-check {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 16px;
  height: 16px;
  margin-top: 1px;
  border: 1px solid var(--line-strong);
  border-radius: 5px;
  background: var(--surface);
  color: transparent;
}

.seed-option.is-on .seed-check {
  border-color: var(--teal);
  background: var(--teal);
  color: #ffffff;
}

.seed-copy {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.seed-copy strong {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--ink);
  font-size: 11.5px;
  font-weight: 680;
}

.seed-copy strong svg {
  color: var(--gold);
}

.seed-copy small {
  color: var(--muted);
  font-size: 10px;
  line-height: 1.5;
}

.form-error {
  border: 1px solid rgba(220, 38, 38, 0.2);
  border-radius: 9px;
  background: var(--danger-soft);
  padding: 8px 10px;
  color: var(--danger);
  font-size: 11px;
  line-height: 1.5;
}

.dialog-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 3px;
  padding-top: 14px;
  border-top: 1px solid var(--line);
}

.restore-link {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--muted);
  font-size: 10px;
  font-weight: 600;
  text-decoration: underline;
  text-decoration-color: var(--line-strong);
  text-underline-offset: 3px;
}

.restore-link:hover {
  color: var(--ink);
}

.dialog-action-buttons {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-left: auto;
}

.dialog-enter-active,
.dialog-leave-active {
  transition: opacity 190ms ease;
}

.dialog-enter-active .new-project-dialog,
.dialog-leave-active .new-project-dialog {
  transition:
    transform 230ms var(--ease-out),
    opacity 190ms ease;
}

.dialog-enter-from,
.dialog-leave-to {
  opacity: 0;
}

.dialog-enter-from .new-project-dialog,
.dialog-leave-to .new-project-dialog {
  opacity: 0;
  transform: translateY(10px) scale(0.975);
}

@media (max-width: 560px) {
  .dialog-head {
    padding: 17px 17px 0;
  }

  .dialog-desc {
    margin: 10px 17px 0;
  }

  .dialog-form {
    padding: 14px 17px 16px;
  }

  .form-grid-2 {
    grid-template-columns: 1fr;
  }

  .dialog-action-buttons {
    margin-left: 0;
    width: 100%;
  }

  .dialog-action-buttons .btn {
    flex: 1;
  }
}
</style>
