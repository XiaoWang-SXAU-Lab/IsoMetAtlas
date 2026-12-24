<script setup>
import { onMounted, ref } from 'vue'
import { PhLockKey, PhArrowClockwise, PhShieldCheck } from '@phosphor-icons/vue'
import { api } from '../api'

const state = ref('checking') // checking | login | ready | error
const authRequired = ref(false)
const token = ref('')
const error = ref('')
const submitting = ref(false)

function cleanError(err) {
  return String(err?.message || err).replace(/^\d{3}:\s*/, '')
}

async function check() {
  state.value = 'checking'
  error.value = ''
  try {
    const status = await api.authStatus()
    authRequired.value = Boolean(status.auth_required)
    if (!status.auth_required || status.authenticated) {
      state.value = 'ready'
    } else {
      state.value = 'login'
    }
  } catch (err) {
    error.value = cleanError(err)
    state.value = 'error'
  }
}

async function submit() {
  if (submitting.value) return
  error.value = ''
  if (!token.value) {
    error.value = 'Enter the API token configured on the server.'
    return
  }
  submitting.value = true
  try {
    const status = await api.login(token.value)
    authRequired.value = Boolean(status.auth_required)
    token.value = ''
    state.value = 'ready'
  } catch (err) {
    error.value = cleanError(err)
  } finally {
    submitting.value = false
  }
}

async function signOut() {
  try {
    await api.logout()
  } catch {
    // A failed logout still returns to the token gate; the next API call will
    // tell us if the session is really gone.
  }
  token.value = ''
  error.value = ''
  state.value = 'login'
}

onMounted(check)
</script>

<template>
  <div v-if="state === 'checking'" class="auth-gate" role="status">
    <div class="auth-card is-compact">
      <PhLockKey :size="22" weight="bold" aria-hidden="true" />
      <p>Checking access…</p>
    </div>
  </div>

  <div v-else-if="state === 'error'" class="auth-gate">
    <div class="auth-card" role="alert">
      <p class="auth-kicker">Connection problem</p>
      <h1>Could not check server access</h1>
      <p class="auth-copy">{{ error }}</p>
      <button class="auth-primary" type="button" @click="check">
        <PhArrowClockwise :size="14" weight="bold" aria-hidden="true" />
        Retry
      </button>
    </div>
  </div>

  <div v-else-if="state === 'login'" class="auth-gate">
    <form class="auth-card" @submit.prevent="submit">
      <div class="auth-icon" aria-hidden="true">
        <PhLockKey :size="22" weight="bold" />
      </div>
      <p class="auth-kicker">Protected server</p>
      <h1>IsoMetAtlas requires an API token</h1>
      <p class="auth-copy">
        Enter the token configured by the server operator. The session is stored in an
        HttpOnly cookie and expires after 30 days of inactivity.
      </p>
      <label class="auth-field">
        <span>API token</span>
        <input
          v-model="token"
          type="password"
          autocomplete="current-password"
          placeholder="Paste API token"
          autofocus
          :disabled="submitting"
        />
      </label>
      <p v-if="error" class="auth-error" role="alert">{{ error }}</p>
      <button class="auth-primary" type="submit" :disabled="submitting || !token">
        <PhShieldCheck :size="14" weight="bold" aria-hidden="true" />
        {{ submitting ? 'Signing in…' : 'Continue' }}
      </button>
      <p class="auth-foot">
        Access is only as private as the connection: serve behind HTTPS when exposing this API
        beyond a trusted network.
      </p>
    </form>
  </div>

  <template v-else>
    <slot />
    <button v-if="authRequired" class="auth-signout" type="button" @click="signOut">
      Sign out
    </button>
  </template>
</template>

<style scoped>
.auth-gate {
  display: grid;
  min-height: 100dvh;
  place-items: center;
  padding: 24px;
  background: var(--paper);
  color: var(--ink);
}

.auth-card {
  width: min(420px, 100%);
  padding: 26px;
  border: 1px solid var(--line);
  border-radius: 12px;
  background: var(--surface);
  box-shadow: 0 18px 50px rgba(15, 27, 51, 0.09);
}

.auth-card.is-compact {
  display: flex;
  width: auto;
  align-items: center;
  gap: 9px;
  padding: 16px 20px;
  color: var(--ink-soft);
  font-size: 12px;
}

.auth-icon {
  display: inline-flex;
  width: 40px;
  height: 40px;
  align-items: center;
  justify-content: center;
  margin-bottom: 14px;
  border-radius: 10px;
  background: var(--teal-soft);
  color: var(--teal-deep);
}

.auth-kicker {
  margin: 0 0 5px;
  color: var(--teal-deep);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 700;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

.auth-card h1 {
  margin: 0;
  color: var(--ink-strong);
  font-size: 19px;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.auth-copy {
  margin: 9px 0 18px;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.55;
}

.auth-field {
  display: grid;
  gap: 5px;
}

.auth-field span {
  color: var(--ink-soft);
  font-size: 10.5px;
  font-weight: 650;
}

.auth-field input {
  width: 100%;
  min-height: 40px;
  padding: 8px 11px;
  border: 1px solid var(--line-strong);
  border-radius: 8px;
  background: var(--surface);
  color: var(--ink-strong);
  font: 12px var(--font-mono);
}

.auth-field input:focus {
  border-color: var(--teal);
  box-shadow: var(--focus-ring);
  outline: none;
}

.auth-error {
  margin: 10px 0 0;
  padding: 8px 10px;
  border: 1px solid #fecaca;
  border-radius: 7px;
  background: var(--danger-soft);
  color: var(--danger);
  font-size: 11px;
  line-height: 1.45;
}

.auth-primary {
  display: inline-flex;
  width: 100%;
  min-height: 40px;
  align-items: center;
  justify-content: center;
  gap: 7px;
  margin-top: 14px;
  border: 0;
  border-radius: 8px;
  background: var(--teal-deep);
  color: #fff;
  font: 600 12px var(--font-sans);
  cursor: pointer;
}

.auth-primary:hover:not(:disabled) {
  background: var(--color-primary-bright);
}

.auth-primary:disabled {
  cursor: not-allowed;
  opacity: 0.55;
}

.auth-foot {
  margin: 14px 0 0;
  color: var(--faint);
  font-size: 10px;
  line-height: 1.45;
}

.auth-signout {
  position: fixed;
  right: 14px;
  bottom: 14px;
  z-index: 2000;
  padding: 6px 10px;
  border: 1px solid var(--line-strong);
  border-radius: 999px;
  background: var(--surface);
  box-shadow: 0 4px 14px rgba(15, 27, 51, 0.12);
  color: var(--ink-soft);
  font: 600 10px var(--font-sans);
  cursor: pointer;
}

.auth-signout:hover {
  border-color: var(--teal);
  color: var(--teal-deep);
}

@media (max-width: 480px) {
  .auth-gate {
    padding: 14px;
  }

  .auth-card {
    padding: 20px;
  }

  .auth-card h1 {
    font-size: 17px;
  }
}
</style>
